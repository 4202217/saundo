package resample

import (
	"math"
	"testing"
)

// resampleTone runs a tone sampled at 48 kHz through a Sinc resampler and
// returns the 44.1 kHz output samples.
func resampleTone(t *testing.T, freq float64, amplitude float64) []int16 {
	t.Helper()
	const inRate = 48000
	const inFrames = inRate * 2
	src := make([]int16, inFrames*2)
	phase := 0.0
	step := 2 * math.Pi * freq / inRate
	for i := 0; i < inFrames; i++ {
		v := int16(math.Round(amplitude * math.Sin(phase)))
		src[i*2], src[i*2+1] = v, v
		phase += step
	}
	next := 0
	pull := func(dst []int16) int {
		n := copy(dst, src[next:])
		next += n
		return n
	}
	r := NewSinc(inRate)
	out := make([]int16, 0, 44100*3/2)
	buf := make([]int16, 352*2)
	for i := 0; i < 200; i++ {
		n := r.Resample(buf, pull)
		if n == 0 {
			break
		}
		out = append(out, buf[:n*2]...)
	}
	return out
}

func toneAmplitude(samples []int16, freq float64) float64 {
	const rate = 44100.0
	n := len(samples) / 2
	var re, im float64
	for i := 0; i < n; i++ {
		angle := 2 * math.Pi * freq * float64(i) / rate
		v := float64(samples[i*2])
		re += v * math.Cos(angle)
		im -= v * math.Sin(angle)
	}
	return 2 * math.Hypot(re, im) / float64(n)
}

func TestSincConstantPassesThrough(t *testing.T) {
	const value = 1234
	r := NewSinc(48000)
	src := make([]int16, 48000*2)
	for i := range src {
		src[i] = value
	}
	next := 0
	pull := func(dst []int16) int {
		n := copy(dst, src[next:])
		next += n
		return n
	}
	out := make([]int16, 352*2)
	for i := 0; i < 50; i++ {
		if got := r.Resample(out, pull); got != 352 {
			t.Fatalf("frame %d produced %d frames, want 352", i, got)
		}
		for j, v := range out {
			if v != value {
				t.Fatalf("frame %d sample %d = %d, want %d", i, j, v, value)
			}
		}
	}
}

func TestSinc48kTo44100FrequencyResponse(t *testing.T) {
	const amplitude = 16000.0
	skip := 4410 // 0.1 s of filter warm-up and startup edge
	length := 44100
	for _, freq := range []float64{1000, 10000, 15000, 19000, 20000} {
		out := resampleTone(t, freq, amplitude)
		if len(out)/2 < skip+length {
			t.Fatalf("%.0f Hz: only %d output frames", freq, len(out)/2)
		}
		window := out[skip*2 : (skip+length)*2]
		got := toneAmplitude(window, freq)
		db := 20 * math.Log10(got/amplitude)
		t.Logf("%5.0f Hz: %.3f dB", freq, db)
		limit := -0.5
		if freq >= 15000 {
			limit = -1.0
		}
		if db < limit {
			t.Fatalf("%.0f Hz response %.2f dB, want >= %.1f dB", freq, db, limit)
		}
	}
}

func TestSincRejectsTonesAboveOutputNyquist(t *testing.T) {
	const amplitude = 16000.0
	const freq = 23000.0 // folds to 21100 Hz at 44.1 kHz without filtering
	out := resampleTone(t, freq, amplitude)
	if len(out)/2 < 44100 {
		t.Fatalf("only %d output frames", len(out)/2)
	}
	window := out[4410*2 : (4410+44100)*2]
	alias := toneAmplitude(window, 44100-freq)
	db := 20 * math.Log10(alias/amplitude)
	t.Logf("23 kHz alias at %.0f Hz: %.1f dB", 44100-freq, db)
	if db > -60 {
		t.Fatalf("23 kHz alias %.1f dB, want <= -60 dB", db)
	}
}

func TestSincRateChangesConsumption(t *testing.T) {
	produced := func(rate float64) int {
		const nominal = 48000.0
		r := NewSinc(int(nominal))
		if rate > 0 {
			r.SetRate(rate)
		}
		stock := int(nominal)
		pull := func(dst []int16) int {
			frames := len(dst) / 2
			if frames > stock {
				frames = stock
			}
			stock -= frames
			return frames * 2
		}
		out := make([]int16, 352*2)
		var n int
		for i := 0; i < 500; i++ {
			p := r.Resample(out, pull)
			if p == 0 {
				break
			}
			n += p
		}
		return n
	}
	if got := produced(0); got < 44100 || got > 44101 {
		t.Fatalf("nominal step produced %d frames, want 44100", got)
	}
	if got := produced(48000 * (1 - 400e-6)); got <= 44110 {
		t.Fatalf("slower source rate produced %d frames, want about 44118", got)
	}
}
