package resample

import "testing"

// feed pulls from a static source with a cursor and counts consumption.
type sliceSource struct {
	samples []int16
	next    int
}

func (s *sliceSource) pull(dst []int16) int {
	n := copy(dst, s.samples[s.next:])
	s.next += n
	return n
}

func constantSource(frames int, l, r int16) *sliceSource {
	samples := make([]int16, frames*2)
	for i := 0; i < frames; i++ {
		samples[i*2], samples[i*2+1] = l, r
	}
	return &sliceSource{samples: samples}
}

func TestPipelineDirectStaysBitExactOnAFullFill(t *testing.T) {
	p := NewPipeline(44100)
	p.SetRate(44100)
	src := make([]int16, 352*10*2)
	for i := range src {
		src[i] = int16((i*29)%50000 - 25000)
	}
	next := 0
	pull := func(dst []int16) int {
		n := copy(dst, src[next:])
		next += n
		return n
	}
	out := make([]int16, 352*2)
	for i := 0; i < 10; i++ {
		if got := p.Resample(out, pull); got != 352 {
			t.Fatalf("packet %d produced %d frames", i, got)
		}
		for j, v := range out {
			if v != src[i*len(out)+j] {
				t.Fatalf("packet %d sample %d = %d, want %d", i, j, v, src[i*len(out)+j])
			}
		}
	}
}

func TestPipelineConcealsAGapThenFadesBackIn(t *testing.T) {
	p := NewPipeline(44100)
	p.SetRate(44100)
	// Establish a steady non-zero signal.
	first := constantSource(352, 10000, -10000)
	out := make([]int16, 352*2)
	if got := p.Resample(out, first.pull); got != 352 {
		t.Fatalf("first block produced %d", got)
	}
	// A short source: 100 real frames then silence.
	src := constantSource(100, 10000, -10000)
	const want = 800
	gap := make([]int16, want*2)
	got := p.Resample(gap, src.pull)
	if got != 100 {
		t.Fatalf("short block produced %d, want 100", got)
	}
	for i := 0; i < 100; i++ {
		if gap[i*2] != 10000 || gap[i*2+1] != -10000 {
			t.Fatalf("real frame %d = (%d, %d)", i, gap[i*2], gap[i*2+1])
		}
	}
	prev := int16(10000)
	for i := 100; i < 100+441 && i < want; i++ {
		v := gap[i*2]
		if v > prev {
			t.Fatalf("concealment rose at frame %d: %d -> %d", i, prev, v)
		}
		prev = v
	}
	if end := gap[(100+440)*2]; end > 100 || end < 0 {
		t.Fatalf("tail after 10 ms = %d, want about -52 dB (<= 100)", end)
	}
	for i := 100 + 441; i < want; i++ {
		if gap[i*2] != 0 || gap[i*2+1] != 0 {
			t.Fatalf("frame %d after the tail = (%d, %d), want exact silence", i, gap[i*2], gap[i*2+1])
		}
	}
	// Audio returns: it fades in over 5 ms instead of jumping from zero.
	back := constantSource(800, 20000, 20000)
	resumed := make([]int16, want*2)
	if g := p.Resample(resumed, back.pull); g != want {
		t.Fatalf("resumed block produced %d", g)
	}
	if v := resumed[0]; v > 2000 {
		t.Fatalf("first resumed frame = %d, want a fade from zero", v)
	}
	for i := 1; i < pipelineFadeFrames; i++ {
		if resumed[i*2] < resumed[(i-1)*2] {
			t.Fatalf("fade-in fell at frame %d", i)
		}
	}
	if v := resumed[pipelineFadeFrames*2]; v != 20000 {
		t.Fatalf("frame after the fade = %d, want 20000", v)
	}
	for i := pipelineFadeFrames; i < want; i++ {
		if resumed[i*2] != 20000 {
			t.Fatalf("frame %d after fade = %d", i, resumed[i*2])
		}
	}
}

func TestPipelineFadesAfterASecondOfDigitalSilence(t *testing.T) {
	p := NewPipeline(44100)
	p.SetRate(44100)
	out := make([]int16, 352*2)
	for {
		src := constantSource(352, 0, 0)
		if got := p.Resample(out, src.pull); got != 352 {
			t.Fatalf("silence block produced %d", got)
		}
		if p.silentFrames >= pipelineSilenceFrames {
			break
		}
	}
	// A non-zero frame after at least one second of exact zeros fades in.
	audio := constantSource(352, 15000, -15000)
	if got := p.Resample(out, audio.pull); got != 352 {
		t.Fatalf("audio block produced %d", got)
	}
	if v := out[0]; v > 1500 {
		t.Fatalf("first frame after silence = %d, want a fade from zero", v)
	}
	if v := out[pipelineFadeFrames*2]; v != 15000 {
		t.Fatalf("frame after fade = %d, want 15000", v)
	}
}

func TestPipelineFallsBackToSincBeyondTheSlipLimit(t *testing.T) {
	p := NewPipeline(44100)
	p.SetRate(44100 * (1 + 500e-6)) // well past the 200 ppm slip limit
	src := constantSource(44100*8, 700, -700)
	out := make([]int16, 352*2)
	sent := 0
	for sent < 44100*6 {
		if got := p.Resample(out, src.pull); got != 352 {
			t.Fatalf("block produced %d at %d", got, sent)
		}
		for j, v := range out {
			if j%2 == 0 && v != 700 {
				t.Fatalf("sample %d at %d = %d, want 700", j, sent, v)
			}
		}
		sent += 352
	}
	if p.direct != nil || p.sinc == nil {
		t.Fatal("500 ppm stayed on the direct slip path instead of falling back")
	}
}

// TestPipelineFallbackFadeCoversTheFirstSincBlock pins the seam after a
// direct-to-sinc fallback: the 5 ms fade must smooth the first block the sinc
// path produces, not the already-continuous direct block that triggered it.
func TestPipelineFallbackFadeCoversTheFirstSincBlock(t *testing.T) {
	p := NewPipeline(44100)
	p.SetRate(44100 * (1 + 500e-6))
	src := constantSource(44100*8, 10000, -10000)
	out := make([]int16, 352*2)
	fallbackAt := -1
	for block := 0; block < 2000; block++ {
		if got := p.Resample(out, src.pull); got != 352 {
			t.Fatalf("block %d produced %d", block, got)
		}
		if p.direct == nil {
			fallbackAt = block
			break
		}
	}
	if fallbackAt < 0 {
		t.Fatal("the pipeline never fell back to sinc")
	}
	if last := out[351*2]; last != 10000 {
		t.Fatalf("last direct sample = %d, want 10000", last)
	}
	silence := constantSource(44100*2, 0, 0)
	if got := p.Resample(out, silence.pull); got != 352 {
		t.Fatalf("first sinc block produced %d", got)
	}
	if out[0] < 9900 || out[2] < 9000 {
		t.Fatalf("first sinc block starts (%d, %d), want a fade from the previous 10000", out[0], out[2])
	}
	if out[pipelineFadeFrames*2] != 0 {
		t.Fatalf("frame after the fade = %d, want 0", out[pipelineFadeFrames*2])
	}
}

func TestPipelineSelectsSincFor48k(t *testing.T) {
	p := NewPipeline(48000)
	p.SetRate(48000)
	if p.sinc == nil || p.direct != nil {
		t.Fatal("48 kHz input did not select the sinc path")
	}
	p.SetInputRate(44100)
	if p.direct == nil || p.sinc != nil {
		t.Fatal("44.1 kHz input did not select the direct path")
	}
}

func TestPipelineConcealDoesNotDisturbTransparentAudio(t *testing.T) {
	p := NewPipeline(48000)
	p.SetRate(48000)
	src := constantSource(48000*2, 4321, -4321)
	out := make([]int16, 352*2)
	for i := 0; i < 20; i++ {
		if got := p.Resample(out, src.pull); got != 352 {
			t.Fatalf("block %d produced %d", i, got)
		}
		for j, v := range out {
			want := int16(4321)
			if j%2 == 1 {
				want = -4321
			}
			if v != want {
				t.Fatalf("block %d sample %d = %d, want %d", i, j, v, want)
			}
		}
	}
	if got := p.StagedFrames(); got < 0 || got > 400 {
		t.Fatalf("staged frames = %d, want the lookahead only", got)
	}
}
