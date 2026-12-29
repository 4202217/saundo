package resample

import "math"

// Sinc converts stereo int16 input at an arbitrary rate to 44.1 kHz with a
// 256-tap windowed-sinc interpolator. Each phase's kernel is normalized to
// unity DC gain, so a constant input comes out at the same value. The
// stopband matches the reference: Blackman-Harris window, 0.947 cutoff,
// flat through 20 kHz for a 48 kHz capture.
const (
	sincTaps   = 256
	sincHalf   = sincTaps / 2
	sincPhases = 256
	sincCutoff = 0.947
)

// Sinc is not safe for concurrent use.
type Sinc struct {
	inputRate int
	rate      float64
	step      float64
	in        []int16
	pos       float64
	table     []float64
}

// NewSinc returns a resampler for inputRate. A non-positive rate is treated
// as 48000, the Windows shared-mode default.
func NewSinc(inputRate int) *Sinc {
	r := &Sinc{}
	r.SetInputRate(inputRate)
	return r
}

// SetInputRate changes the source rate and resets the stream position.
func (r *Sinc) SetInputRate(rate int) {
	if rate <= 0 {
		rate = 48000
	}
	if rate == r.inputRate {
		return
	}
	r.inputRate = rate
	r.rate = float64(rate)
	r.step = float64(rate) / RaopRate
	r.in = r.in[:0]
	r.pos = 0
	r.table = buildSincTable(rate)
}

// SetRate applies the measured source rate without resetting the position,
// so the cushion controller's small correction is a step change on the same
// stream rather than a seam.
func (r *Sinc) SetRate(rate float64) {
	if rate > 0 {
		r.rate = rate
		r.step = rate / RaopRate
	}
}

// seed installs source frames that were already pulled from the ring.
func (r *Sinc) seed(samples []int16) {
	if len(samples) == 0 {
		return
	}
	r.in = append(r.in[:0], samples...)
	r.pos = 0
}

// StagedFrames is the source audio ahead of the current output position.
func (r *Sinc) StagedFrames() int {
	rem := len(r.in)/2 - int(math.Floor(r.pos))
	if rem < 0 {
		return 0
	}
	return rem
}

// Resample fills dst with 44.1 kHz stereo frames. Positions whose centre
// falls past the staged source are left in silence, and the remaining source
// history is dropped so a later segment starts clean.
func (r *Sinc) Resample(dst []int16, pull func([]int16) int) int {
	want := len(dst) / 2
	if want == 0 {
		return 0
	}
	// Pull enough lookahead for the whole destination block in one go: the
	// kernel reads sincHalf frames ahead of the last output position.
	lastPos := r.pos + r.step*float64(want-1)
	need := int(math.Floor(lastPos)) + sincHalf + 2
	r.in = topUp(r.in, need, pull)
	frames := len(r.in) / 2
	produced := 0
	for produced < want {
		i := int(math.Floor(r.pos))
		if i >= frames {
			break
		}
		frac := r.pos - float64(i)
		fidx := frac * sincPhases
		p0 := int(fidx)
		t := fidx - float64(p0)
		w0 := r.table[p0*sincTaps : (p0+1)*sincTaps]
		w1 := r.table[(p0+1)*sincTaps : (p0+2)*sincTaps]
		base := i - sincHalf + 1
		var l, rr float64
		if base >= 0 && base+sincTaps <= frames {
			p := r.in[base*2:]
			for k := 0; k < sincTaps; k++ {
				w := w0[k] + (w1[k]-w0[k])*t
				l += float64(p[k*2]) * w
				rr += float64(p[k*2+1]) * w
			}
		} else {
			for k := 0; k < sincTaps; k++ {
				w := w0[k] + (w1[k]-w0[k])*t
				j := base + k
				var sL, sR int16
				switch {
				case j < 0:
					// Hold the first frame for the pre-history a fresh
					// segment does not have instead of ramping from zero.
					sL, sR = r.in[0], r.in[1]
				case j < frames:
					sL, sR = r.in[j*2], r.in[j*2+1]
				}
				l += float64(sL) * w
				rr += float64(sR) * w
			}
		}
		dst[produced*2] = clampRound(l)
		dst[produced*2+1] = clampRound(rr)
		produced++
		r.pos += r.step
	}
	if produced < want {
		clear(dst[produced*2:])
	}
	keepFrom := int(math.Floor(r.pos)) - sincHalf + 1
	if keepFrom > frames {
		keepFrom = frames
	}
	if keepFrom > 0 {
		copy(r.in, r.in[keepFrom*2:])
		r.in = r.in[:(frames-keepFrom)*2]
		r.pos -= float64(keepFrom)
	}
	if produced < want {
		// A gap: drop history so the next segment does not convolve with it.
		r.in = r.in[:0]
		r.pos = 0
	}
	return produced
}

func buildSincTable(inputRate int) []float64 {
	cutoff := 0.5 * sincCutoff
	if inputRate > RaopRate {
		cutoff *= float64(RaopRate) / float64(inputRate)
	}
	table := make([]float64, (sincPhases+1)*sincTaps)
	for p := 0; p <= sincPhases; p++ {
		frac := float64(p%sincPhases) / float64(sincPhases)
		row := table[p*sincTaps : (p+1)*sincTaps]
		var sum float64
		for k := 0; k < sincTaps; k++ {
			d := frac + float64(sincHalf-1) - float64(k)
			if math.Abs(d) >= float64(sincHalf) {
				continue
			}
			h := 2 * cutoff * sinc(2*cutoff*d) * blackmanHarris(d/float64(sincHalf))
			row[k] = h
			sum += h
		}
		if sum != 0 {
			for k := range row {
				row[k] /= sum
			}
		}
	}
	return table
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	px := math.Pi * x
	return math.Sin(px) / px
}

func blackmanHarris(x float64) float64 {
	p := math.Pi * x
	return 0.35875 + 0.48829*math.Cos(p) + 0.14128*math.Cos(2*p) + 0.01168*math.Cos(3*p)
}
