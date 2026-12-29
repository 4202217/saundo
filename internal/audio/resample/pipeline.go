package resample

import (
	"math"

	"saundo/internal/pcmdump"
)

// Pipeline is the sender's sample pipeline. It picks the bit-exact direct
// path when the capture rate already equals 44.1 kHz and the windowed-sinc
// resampler otherwise, then smooths stream boundaries:
//
//   - a short fill gets a 10 ms exponential decay tail (-52 dB at its end)
//     instead of a hard cut to zero, then exact silence;
//   - audio returning after a gap fades in over 5 ms;
//   - audio resuming after at least one second of exact digital silence
//     gets the same 5 ms boundary fade.
//
// A full, continuous fill is written through untouched, so the direct path
// stays bit-exact and a flat signal through the sinc path stays flat.
const (
	pipelineFadeFrames    = 220 // 5 ms at 44.1 kHz
	pipelineConcealFrames = 441 // 10 ms
	pipelineSilenceFrames = RaopRate
)

// Pipeline implements Resampler.
type Pipeline struct {
	inputRate int
	rate      float64
	direct    *directPath
	sinc      *Sinc

	lastL, lastR     int16
	originL, originR int16
	fadeLeft         int
	missing          bool
	concealLeft      int
	concealFromL     int16
	concealFromR     int16
	silentFrames     int

	dump        *pcmdump.Dump
	dumpChecked bool
	fallbacked  bool
	slipIns     uint64
	slipDel     uint64
}

// NewPipeline returns a pipeline for a capture at inputRate.
func NewPipeline(inputRate int) *Pipeline {
	if inputRate <= 0 {
		inputRate = 48000
	}
	p := &Pipeline{inputRate: inputRate, rate: float64(inputRate)}
	p.selectPath()
	return p
}

func (p *Pipeline) selectPath() {
	if p.inputRate == RaopRate {
		p.sinc = nil
		p.direct = newDirect(p.inputRate)
		p.direct.SetRate(p.rate)
		return
	}
	p.direct = nil
	p.sinc = NewSinc(p.inputRate)
	p.sinc.SetRate(p.rate)
}

// SetInputRate changes the capture rate and starts a new stream position.
func (p *Pipeline) SetInputRate(rate int) {
	if rate <= 0 {
		rate = 48000
	}
	if rate == p.inputRate {
		return
	}
	p.inputRate = rate
	p.rate = float64(rate)
	p.selectPath()
	// A dump records one input rate. Close it so the next block opens a fresh
	// capture at the new rate instead of appending mixed rates to one file.
	if p.dump != nil {
		p.dump.Close()
		p.dump = nil
		p.dumpChecked = false
	}
}

// SetRate applies the measured source rate. The direct path turns it into a
// frame debt; the sinc path uses it as its step.
func (p *Pipeline) SetRate(rate float64) {
	if rate <= 0 {
		return
	}
	p.rate = rate
	if p.direct != nil {
		p.direct.SetRate(rate)
	}
	if p.sinc != nil {
		p.sinc.SetRate(rate)
	}
}

// Close releases a PCM dump if this pipeline opened one.
func (p *Pipeline) Close() {
	if p.dump != nil {
		p.dump.Close()
		p.dump = nil
	}
}

// StagedFrames is the source audio buffered inside the resampler.
func (p *Pipeline) StagedFrames() int {
	if p.direct != nil {
		return p.direct.StagedFrames()
	}
	return p.sinc.StagedFrames()
}

func (p *Pipeline) mode() string {
	if p.direct != nil {
		return "direct"
	}
	return "sinc"
}

// Resample fills dst with 44.1 kHz stereo frames and returns how many came
// from real input. A short return means the rest of dst is the concealment
// tail and silence.
func (p *Pipeline) Resample(dst []int16, pull func([]int16) int) int {
	want := len(dst) / 2
	if want == 0 {
		return 0
	}
	if !p.dumpChecked {
		p.dumpChecked = true
		p.dump = pcmdump.Open(p.inputRate, RaopRate, p.mode())
	}
	if p.dump != nil {
		pull = p.dump.WrapInput(pull)
	}
	produced := 0
	fellBack := false
	if p.direct != nil {
		produced = p.direct.Resample(dst, pull)
		p.slipIns, p.slipDel = p.direct.inserts, p.direct.deletes
		if p.direct.fallbackDue() {
			seed := p.direct.takeStaging()
			p.direct = nil
			p.sinc = NewSinc(p.inputRate)
			p.sinc.SetRate(p.rate)
			p.sinc.seed(seed)
			p.fallbacked = true
			// The fade belongs to the seam the sinc path opens, so arm it
			// after this block's smoothing and let the next block take it.
			fellBack = true
		}
	} else {
		produced = p.sinc.Resample(dst, pull)
	}
	p.smooth(dst, produced, want)
	if fellBack && produced >= want {
		p.startFade()
	}
	if p.dump != nil {
		p.dump.WriteOutput(dst[:want*2])
		p.dump.Update(p.mode(), p.fallbacked, p.slipIns, p.slipDel)
	}
	return produced
}

func (p *Pipeline) startFade() {
	p.originL, p.originR = p.lastL, p.lastR
	p.fadeLeft = pipelineFadeFrames
}

func (p *Pipeline) smooth(dst []int16, produced, want int) {
	for i := 0; i < produced; i++ {
		j := i * 2
		l, r := dst[j], dst[j+1]
		if p.missing {
			p.missing = false
			p.concealLeft = 0
			p.startFade()
		}
		if p.silentFrames >= pipelineSilenceFrames && (l != 0 || r != 0) {
			p.startFade()
		}
		if l == 0 && r == 0 {
			if p.silentFrames < pipelineSilenceFrames {
				p.silentFrames++
			}
		} else {
			p.silentFrames = 0
		}
		if p.fadeLeft > 0 {
			done := pipelineFadeFrames - p.fadeLeft
			t := float64(done) / float64(pipelineFadeFrames)
			w := 0.5 - 0.5*math.Cos(math.Pi*t)
			l = clampRound(float64(p.originL)*(1-w) + float64(l)*w)
			r = clampRound(float64(p.originR)*(1-w) + float64(r)*w)
			dst[j], dst[j+1] = l, r
			p.fadeLeft--
		}
		p.lastL, p.lastR = l, r
	}
	if produced >= want {
		return
	}
	if !p.missing {
		p.missing = true
		p.concealLeft = pipelineConcealFrames
		p.concealFromL, p.concealFromR = p.lastL, p.lastR
		p.fadeLeft = 0
	}
	for i := produced; i < want; i++ {
		var l, r int16
		if p.concealLeft > 0 {
			done := pipelineConcealFrames - p.concealLeft + 1
			level := math.Exp(-6.0 * float64(done) / float64(pipelineConcealFrames))
			l = clampRound(float64(p.concealFromL) * level)
			r = clampRound(float64(p.concealFromR) * level)
			p.concealLeft--
		}
		dst[i*2], dst[i*2+1] = l, r
		p.lastL, p.lastR = l, r
	}
}
