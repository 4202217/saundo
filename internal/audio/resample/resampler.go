package resample

import "math"

// Resampler is the sender's pull interface for converting captured stereo
// int16 frames to its 44.1 kHz output stream. Resample fills len(dst)/2
// output frames and returns how many came from real input; the remainder is
// written by the implementation (Pipeline conceals gaps, the simple
// resamplers pad silence). StagedFrames is the source audio held inside the
// resampler.
type Resampler interface {
	SetInputRate(rate int)
	SetRate(rate float64)
	Resample(dst []int16, pull func([]int16) int) int
	StagedFrames() int
	// Close releases resources the implementation holds, such as an active
	// PCM dump. It is idempotent.
	Close()
}

// topUp pulls into in until it holds at least need stereo frames or pull has
// nothing left. pull fills a slice of interleaved stereo int16 samples and
// returns the number of samples written.
func topUp(in []int16, need int, pull func([]int16) int) []int16 {
	for len(in)/2 < need {
		deficit := need - len(in)/2
		chunk := deficit
		if chunk > 4096 {
			chunk = 4096
		}
		old := len(in)
		want := old + chunk*2
		if cap(in) < want {
			grown := make([]int16, len(in), max(cap(in)*2, want))
			copy(grown, in)
			in = grown
		}
		in = in[:want]
		n := pull(in[old:want])
		n -= n % 2
		in = in[:old+n]
		if n == 0 {
			break
		}
	}
	return in
}

// clampRound converts a float sample to int16 with round to nearest and
// saturation. NaN becomes silence; infinities saturate.
func clampRound(v float64) int16 {
	if math.IsNaN(v) {
		return 0
	}
	r := math.Round(v)
	if r > 32767 {
		return 32767
	}
	if r < -32768 {
		return -32768
	}
	return int16(r)
}
