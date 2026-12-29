package resample

import "math"

// The direct path is used when the capture rate already equals the 44.1 kHz
// stream rate: every sample is copied untouched and the slow capture-clock
// difference is absorbed by moving the stream one frame at a time. A slip
// interpolates a 64-frame window at the quietest, flattest point of the
// block; everything outside the window stays bit-exact.
//
// At the 200 ppm limit a slip lands about every 0.1 s. A sustained
// correction beyond that hands the stream to the windowed-sinc resampler.
const (
	slipWindow           = 64
	directLimitPPM       = 200.0
	directFallbackFrames = 5 * RaopRate // 5 s of output frames above the limit
	directSlipMinOutput  = slipWindow + 5
)

type directPath struct {
	inputRate  int
	rate       float64
	in         []int16
	debt       float64
	overFrames int64
	slips      uint64
	inserts    uint64
	deletes    uint64
}

func newDirect(inputRate int) *directPath {
	if inputRate <= 0 {
		inputRate = 48000
	}
	return &directPath{inputRate: inputRate, rate: float64(inputRate)}
}

func (d *directPath) SetRate(rate float64) {
	if rate > 0 {
		d.rate = rate
	}
}

func (d *directPath) drift() float64 {
	return d.rate/float64(d.inputRate) - 1
}

// StagedFrames is the source audio not yet copied to the output.
func (d *directPath) StagedFrames() int {
	return len(d.in) / 2
}

// fallbackDue reports whether the clock difference has stayed beyond the
// slip range long enough to warrant the windowed-sinc path.
func (d *directPath) fallbackDue() bool {
	return d.overFrames >= directFallbackFrames
}

func (d *directPath) takeStaging() []int16 {
	out := append([]int16(nil), d.in...)
	d.in = d.in[:0]
	return out
}

// Resample copies 44.1 kHz stereo frames to dst, inserting or deleting one
// frame when the cumulative clock debt reaches a full frame.
func (d *directPath) Resample(dst []int16, pull func([]int16) int) int {
	want := len(dst) / 2
	if want == 0 {
		return 0
	}
	drift := d.drift()
	if drift > directLimitPPM*1e-6 || drift < -directLimitPPM*1e-6 {
		d.overFrames += int64(want)
	} else {
		d.overFrames = 0
	}
	need := want
	if drift > 0 && want >= directSlipMinOutput {
		need = want + 1
	}
	if len(d.in)/2 < need {
		d.in = topUp(d.in, need, pull)
	}
	frames := len(d.in) / 2
	if frames < want {
		n := frames
		copy(dst, d.in[:n*2])
		clear(dst[n*2:])
		d.in = d.in[:0]
		return n
	}
	slip := 0 // +1 stretches the stream (inserts a frame), -1 drops a source frame
	if drift != 0 && want >= directSlipMinOutput {
		d.debt += drift * float64(want)
		switch {
		case d.debt >= 1 && frames >= want+1:
			slip = -1
		case d.debt <= -1 && frames >= want-1:
			slip = 1
		}
	}
	consumed := want
	switch slip {
	case -1:
		start := placeSlip(d.in, want+1)
		applySlip(dst, d.in, want+1, want, start, -1)
		consumed = want + 1
		d.debt -= 1
		d.slips++
		d.deletes++
	case 1:
		start := placeSlip(d.in, want-1)
		applySlip(dst, d.in, want-1, want, start, 1)
		consumed = want - 1
		d.debt += 1
		d.slips++
		d.inserts++
	default:
		copy(dst, d.in[:want*2])
	}
	remaining := frames - consumed
	copy(d.in, d.in[consumed*2:])
	d.in = d.in[:remaining*2]
	return want
}

// placeSlip returns the window start that disturbs the signal least: quiet
// and with a small slope, so interpolating across it cannot be heard. The
// caller guarantees frames >= slipWindow+4.
func placeSlip(in []int16, frames int) int {
	last := frames - slipWindow - 2
	best := math.Inf(1)
	bestAt := 1
	for n := 1; n <= last; n++ {
		l0 := float64(in[(n-1)*2])
		r0 := float64(in[(n-1)*2+1])
		dl := math.Abs(float64(in[n*2]) - l0)
		dr := math.Abs(float64(in[n*2+1]) - r0)
		score := math.Abs(l0) + math.Abs(r0) + dl + dr
		if score < best {
			best, bestAt = score, n
		}
	}
	return bestAt
}

// applySlip copies one block of frames and moves the stream by exactly one
// frame inside the 64-frame window at start. direction > 0 inserts a frame
// (producing slipWindow+1 outputs from the window), direction < 0 deletes
// one (producing slipWindow-1); frames outside the window are copied as-is.
func applySlip(dst, in []int16, frames, want, start, direction int) {
	produced := slipWindow - 1
	if direction > 0 {
		produced = slipWindow + 1
	}
	copy(dst, in[:start*2])
	out := start
	for j := 0; j < produced; j++ {
		pos := float64(j) * float64(slipWindow) / float64(produced)
		whole := int(math.Floor(pos))
		idx := start + whole
		frac := pos - float64(whole)
		dst[out*2] = hermite(in, frames, idx, frac, 0)
		dst[out*2+1] = hermite(in, frames, idx, frac, 1)
		out++
	}
	tailFrom := start + slipWindow
	copy(dst[out*2:want*2], in[tailFrom*2:frames*2])
}

// hermite is Catmull-Rom interpolation; frac == 0 returns in[index] exactly.
func hermite(in []int16, frames, index int, frac float64, ch int) int16 {
	t := frac
	t2 := t * t
	t3 := t2 * t
	w0 := 0.5 * (-t3 + 2*t2 - t)
	w1 := 0.5 * (3*t3 - 5*t2 + 2)
	w2 := 0.5 * (-3*t3 + 4*t2 + t)
	w3 := 0.5 * (t3 - t2)
	at := func(i int) float64 {
		if i < 0 {
			i = 0
		}
		if i >= frames {
			i = frames - 1
		}
		return float64(in[i*2+ch])
	}
	return clampRound(w0*at(index-1) + w1*at(index) + w2*at(index+1) + w3*at(index+2))
}
