package resample

import (
	"math"
	"testing"
)

// TestDirectCopiesBitExact pins the pass-through contract: at the stream
// rate with no clock error every sample reaches the output untouched.
func TestDirectCopiesBitExact(t *testing.T) {
	d := newDirect(44100)
	src := make([]int16, 44100*2)
	for i := range src {
		src[i] = int16((i*37)%60000 - 30000)
	}
	next := 0
	pull := func(dst []int16) int {
		n := copy(dst, src[next:])
		next += n
		return n
	}
	out := make([]int16, 352*2)
	for i := 0; i < 100; i++ {
		if got := d.Resample(out, pull); got != 352 {
			t.Fatalf("frame %d produced %d", i, got)
		}
		for j, v := range out {
			if v != src[i*len(out)+j] {
				t.Fatalf("frame %d sample %d = %d, want %d", i, j, v, src[i*len(out)+j])
			}
		}
	}
	if d.slips != 0 {
		t.Fatalf("a zero clock error made %d slips", d.slips)
	}
}

// TestDirectSlipsAbsorbClockDrift pins the arithmetic: a 20 ppm rate opens
// about 0.9 frames per second, and each slip moves the stream exactly one
// source frame while leaving the block outside its window untouched.
func TestDirectSlipsAbsorbClockDrift(t *testing.T) {
	d := newDirect(44100)
	d.SetRate(44100 * (1 + 20e-6))
	const seconds = 10
	inFrames := 44100 * (seconds + 2)
	src := make([]int16, inFrames*2)
	for i := 0; i < inFrames; i++ {
		v := int16((i*13)%20000 - 10000)
		src[i*2], src[i*2+1] = v, -v
	}
	next := 0
	pull := func(dst []int16) int {
		n := copy(dst, src[next:])
		next += n
		return n
	}
	out := make([]int16, 352*2)
	sent := 0
	for sent < 44100*seconds {
		if got := d.Resample(out, pull); got != 352 {
			t.Fatalf("short fill %d after %d frames", got, sent)
		}
		sent += 352
	}
	if d.slips < 7 || d.slips > 11 {
		t.Fatalf("20 ppm over %d s made %d slips, want 7..11", seconds, d.slips)
	}
	// Every delete slip consumes one extra source frame: raw source frames
	// pulled minus the staged lookahead equals output frames plus slips.
	staged := d.StagedFrames()
	consumed := sent + int(d.slips)
	if got := next/2 - staged; got != consumed {
		t.Fatalf("source accounting: %d pulled, %d staged = %d consumed, want %d (output %d + slips %d)",
			next/2, staged, got, consumed, sent, d.slips)
	}
}

func TestPlaceSlipPicksTheQuietestWindow(t *testing.T) {
	const frames = 352
	in := make([]int16, frames*2)
	for i := 0; i < frames; i++ {
		in[i*2] = 9000
		in[i*2+1] = -9000
	}
	// A quiet flat stretch at frames 120..190.
	for i := 120; i < 190; i++ {
		in[i*2], in[i*2+1] = 0, 0
	}
	start := placeSlip(in, frames)
	if start < 120 || start > 190-slipWindow {
		t.Fatalf("slip window starts at %d, want it inside the quiet stretch", start)
	}
}

func TestApplySlipMovesExactlyOneFrame(t *testing.T) {
	const want = 352
	for _, direction := range []int{1, -1} {
		frames := want - direction // insert consumes want-1, delete consumes want+1
		in := make([]int16, frames*2)
		for i := 0; i < frames; i++ {
			in[i*2] = int16(i * 3)
			in[i*2+1] = int16(-i * 3)
		}
		start := 40
		// Silence the window so interpolation cannot confuse the check.
		for i := start; i < start+slipWindow; i++ {
			in[i*2], in[i*2+1] = 0, 0
		}
		out := make([]int16, want*2)
		applySlip(out, in, frames, want, start, direction)
		for i := 0; i < start; i++ {
			if out[i*2] != in[i*2] || out[i*2+1] != in[i*2+1] {
				t.Fatalf("direction %d: frame %d before the window changed", direction, i)
			}
		}
		tailOut := start + slipWindow - 1
		if direction > 0 {
			tailOut = start + slipWindow + 1
		}
		for i := start + slipWindow; i < frames; i++ {
			j := i + direction // insert shifts the tail later, delete earlier
			if j < tailOut || j >= want {
				continue
			}
			if out[j*2] != in[i*2] || out[j*2+1] != in[i*2+1] {
				t.Fatalf("direction %d: tail frame %d changed", direction, i)
			}
		}
	}
}

func TestHermiteIsExactAtTheSample(t *testing.T) {
	in := []int16{10, 20, 30, 40, 50, 60, 70, 80}
	for i := 1; i+2 < len(in)/2; i++ {
		if got := hermite(in, len(in)/2, i, 0, 0); got != in[i*2] {
			t.Fatalf("frac 0 at %d = %d, want %d", i, got, in[i*2])
		}
	}
	for frac := 0.1; frac < 1; frac += 0.2 {
		got := float64(hermite(in, len(in)/2, 2, frac, 0))
		if math.Abs(got-float64(in[2*2])) > 25 {
			t.Fatalf("frac %.1f overshot the range: %f", frac, got)
		}
	}
}
