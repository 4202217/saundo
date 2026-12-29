// Command pcm-report inspects a SAUNDO_PCM_DUMP capture.
//
// A dump consists of <prefix>.<n>.in.raw (source-rate capture frames),
// <prefix>.<n>.out.raw (the 44.1 kHz frames entering the encoder) and
// <prefix>.<n>.json (metadata), all interleaved stereo little-endian 16-bit.
// The report measures levels, checks bit-exact equality when both sides run
// at 44.1 kHz, and measures the input-to-output response at a list of tones.
// -write-wav writes a reference tone sequence to play through the system
// output for a capture test.
package main

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"saundo/internal/audio/resample"
	"saundo/internal/pcmdump"
)

const (
	outputRate       = 44100
	presentAmplitude = 32768 * 1e-4
)

type toneResult struct {
	Freq        float64
	InDB        float64
	OutDB       float64
	Response    float64
	OutShiftPPM float64
	Present     bool
}

type analysis struct {
	InRate, OutRate     int
	InFrames, OutFrames int
	InPeak, InRMS       float64
	OutPeak, OutRMS     float64
	InDC, OutDC         float64
	Compared            int
	Mismatches          int
	MaxDiff             int
	FirstMismatch       int
	Tones               []toneResult
}

func main() {
	inPath := flag.String("in", "", "path to <prefix>.in.raw")
	outPath := flag.String("out", "", "path to <prefix>.out.raw")
	prefix := flag.String("prefix", "", "dump prefix; -in/-out are derived from it and -index")
	index := flag.Int("index", 1, "dump instance index for -prefix")
	tonesFlag := flag.String("tones", "1000,10000,15000,19000,20000", "comma-separated tone frequencies in Hz")
	skip := flag.Float64("skip", 0, "seconds to skip at the start in whole-file mode (ignored with -segments)")
	segments := flag.Bool("segments", true, "locate each tone in the input and measure the middle 70% of its segment (set false for whole-file DFT)")
	inRateFlag := flag.Int("in-rate", 0, "override the input sample rate from the sidecar metadata")
	writeWAV := flag.String("write-wav", "", "write a reference tone sequence WAV to this path instead of analysing")
	rate := flag.Int("rate", 48000, "sample rate for -write-wav")
	seconds := flag.Float64("tone-seconds", 0.7, "duration of each tone for -write-wav")
	amplitude := flag.Float64("amplitude", 16000, "tone amplitude for -write-wav")
	replayRate := flag.Int("replay-rate", 0, "run a deterministic test signal through the production pipeline at this rate and analyse its dump (needs -prefix)")
	replayBlocks := flag.Int("replay-blocks", 125, "352-frame blocks for -replay-rate")
	flag.Parse()

	tones, err := parseTones(*tonesFlag)
	if err != nil {
		fail("%v", err)
	}
	if *writeWAV != "" {
		if err := writeToneWAV(*writeWAV, *rate, tones, *seconds, *amplitude); err != nil {
			fail("%v", err)
		}
		fmt.Printf("wrote %s (%d Hz, %d tones, %.1f s each, amplitude %.0f)\n",
			*writeWAV, *rate, len(tones), *seconds, *amplitude)
		return
	}
	if *replayRate > 0 {
		if *prefix == "" {
			fail("-replay-rate needs -prefix")
		}
		base, err := replayPCM(*replayRate, *prefix, *replayBlocks)
		if err != nil {
			fail("replay: %v", err)
		}
		*inPath = base + ".in.raw"
		*outPath = base + ".out.raw"
	}

	if *prefix != "" {
		base := fmt.Sprintf("%s.%d", *prefix, *index)
		if *inPath == "" {
			*inPath = base + ".in.raw"
		}
		if *outPath == "" {
			*outPath = base + ".out.raw"
		}
	}
	if *inPath == "" || *outPath == "" {
		fail("supply -prefix or both -in and -out")
	}
	in, err := readRaw(*inPath)
	if err != nil {
		fail("input: %v", err)
	}
	out, err := readRaw(*outPath)
	if err != nil {
		fail("output: %v", err)
	}
	var m *pcmdump.Meta
	if path := metaPath(*inPath, *outPath); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			var parsed pcmdump.Meta
			if json.Unmarshal(data, &parsed) == nil {
				m = &parsed
			}
		}
	}
	inRate := outputRate
	if *inRateFlag > 0 {
		inRate = *inRateFlag
	} else if m != nil && m.InputRate > 0 {
		inRate = m.InputRate
	}
	a := analyze(in, out, inRate, outputRate, tones, *skip)
	spanCount := 0
	if *segments {
		a.Tones = analyzeTones(in, out, inRate, outputRate, tones)
		for _, t := range a.Tones {
			if t.Present {
				spanCount++
			}
		}
	}

	fmt.Printf("input : %s\n", *inPath)
	fmt.Printf("output: %s\n", *outPath)
	if m != nil {
		fmt.Printf("meta  : mode=%s fallback=%v slipsInsert=%d slipsDelete=%d startedAt=%s\n",
			m.Mode, m.Fallback, m.SlipsInsert, m.SlipsDelete, m.StartedAt)
	}
	fmt.Printf("  frames: in %d @ %d Hz (%.3f s), out %d @ %d Hz (%.3f s)\n",
		a.InFrames, a.InRate, float64(a.InFrames)/float64(a.InRate),
		a.OutFrames, a.OutRate, float64(a.OutFrames)/float64(a.OutRate))
	fmt.Printf("  levels: in peak %.2f dBFS rms %.2f dBFS dc %.4f | out peak %.2f dBFS rms %.2f dBFS dc %.4f\n",
		a.InPeak, a.InRMS, a.InDC, a.OutPeak, a.OutRMS, a.OutDC)
	if a.InRate == a.OutRate {
		verdict := "YES"
		if a.Mismatches > 0 {
			verdict = "NO"
		}
		fmt.Printf("  bit-exact: %s (%d samples compared, %d mismatches, max |diff|=%d, first mismatch at sample %d)\n",
			verdict, a.Compared, a.Mismatches, a.MaxDiff, a.FirstMismatch)
	} else {
		fmt.Printf("  bit-exact: not applicable (input %d Hz -> output %d Hz)\n", a.InRate, a.OutRate)
	}
	if *segments && len(tones) > 0 {
		fmt.Printf("  segments: %d of %d tones located in input\n", spanCount, len(tones))
	}
	if len(a.Tones) > 0 {
		fmt.Println("  tone response (left channel, Hann windowed):")
	}
	for _, t := range a.Tones {
		if !t.Present {
			fmt.Printf("    %8.1f Hz : in %7.2f dBFS (no usable input tone)  out %7.2f dBFS\n", t.Freq, t.InDB, t.OutDB)
			continue
		}
		fmt.Printf("    %8.1f Hz : in %7.2f dBFS  out %7.2f dBFS  response %+6.2f dB",
			t.Freq, t.InDB, t.OutDB, t.Response)
		if *segments {
			fmt.Printf("  (pitch %+d ppm)", int(math.Round(t.OutShiftPPM)))
		}
		fmt.Println()
	}
}

func fail(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "pcm-report: "+format+"\n", args...)
	os.Exit(1)
}

func metaPath(inPath, outPath string) string {
	for _, p := range []string{inPath, outPath} {
		for _, suffix := range []string{".in.raw", ".out.raw"} {
			if strings.HasSuffix(p, suffix) {
				return strings.TrimSuffix(p, suffix) + ".json"
			}
		}
	}
	return ""
}

func parseTones(s string) ([]float64, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	var out []float64
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		f, err := strconv.ParseFloat(part, 64)
		if err != nil || f <= 0 {
			return nil, fmt.Errorf("bad tone frequency %q", part)
		}
		out = append(out, f)
	}
	return out, nil
}

func readRaw(path string) ([]int16, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	frames := len(data) / 4
	samples := frames * 2
	out := make([]int16, samples)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(data[i*2:]))
	}
	return out, nil
}

func analyze(in, out []int16, inRate, outRate int, tones []float64, skip float64) analysis {
	a := analysis{
		InRate:        inRate,
		OutRate:       outRate,
		InFrames:      len(in) / 2,
		OutFrames:     len(out) / 2,
		FirstMismatch: -1,
	}
	a.InPeak, a.InRMS, a.InDC = stats(in)
	a.OutPeak, a.OutRMS, a.OutDC = stats(out)
	a.Compared, a.Mismatches, a.MaxDiff, a.FirstMismatch = exactCompare(in, out)
	for _, f := range tones {
		inAmp := toneAmplitude(in, inRate, f, skip)
		outAmp := toneAmplitude(out, outRate, f, skip)
		r := toneResult{
			Freq:    f,
			InDB:    dbfs(inAmp),
			OutDB:   dbfs(outAmp),
			Present: inAmp > presentAmplitude,
		}
		r.Response = r.OutDB - r.InDB
		a.Tones = append(a.Tones, r)
	}
	return a
}

func dbfs(amplitude float64) float64 {
	if amplitude <= 0 {
		return -200
	}
	return 20 * math.Log10(amplitude/32768)
}

func stats(samples []int16) (peakDB, rmsDB, dc float64) {
	frames := len(samples) / 2
	if frames == 0 {
		return -200, -200, 0
	}
	var peak, sumSq, sumL float64
	for i := 0; i < frames; i++ {
		l := float64(samples[i*2])
		r := float64(samples[i*2+1])
		if math.Abs(l) > peak {
			peak = math.Abs(l)
		}
		if math.Abs(r) > peak {
			peak = math.Abs(r)
		}
		sumSq += (l*l + r*r) / 2
		sumL += l
	}
	return dbfs(peak), dbfs(math.Sqrt(sumSq / float64(frames))), sumL / float64(frames)
}

func exactCompare(in, out []int16) (compared, mismatches, maxDiff, first int) {
	first = -1
	n := len(in)
	if len(out) < n {
		n = len(out)
	}
	for i := 0; i < n; i++ {
		d := int32(in[i]) - int32(out[i])
		if d < 0 {
			d = -d
		}
		if d == 0 {
			continue
		}
		mismatches++
		if first < 0 {
			first = i
		}
		if int(d) > maxDiff {
			maxDiff = int(d)
		}
	}
	return n, mismatches, maxDiff, first
}

// toneAmplitude estimates the amplitude of a sinusoid at freq using a Hann
// windowed DFT over the left channel after skip seconds.
func toneAmplitude(samples []int16, rate int, freq, skip float64) float64 {
	return toneAmplitudeRange(samples, rate, freq, skip, float64(len(samples)/2)/float64(rate))
}

// toneAmplitudeRange is the same estimate over [startSec, endSec).
func toneAmplitudeRange(samples []int16, rate int, freq, startSec, endSec float64) float64 {
	frames := len(samples) / 2
	if rate <= 0 || frames < 4 {
		return 0
	}
	start := int(math.Round(startSec * float64(rate)))
	end := int(math.Round(endSec * float64(rate)))
	if start < 0 {
		start = 0
	}
	if end > frames {
		end = frames
	}
	n := end - start
	if n < 4 {
		return 0
	}
	var re, im, sumW float64
	step := 2 * math.Pi * freq / float64(rate)
	denom := float64(n - 1)
	for i := 0; i < n; i++ {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/denom)
		v := float64(samples[(start+i)*2])
		a := step * float64(i)
		re += v * w * math.Cos(a)
		im -= v * w * math.Sin(a)
		sumW += w
	}
	return 2 * math.Hypot(re, im) / sumW
}

type timeSpan struct {
	start, end float64
}

// findToneSpan locates the strongest run of a tone in samples by measuring
// the tone amplitude in consecutive 100 ms blocks. It lets a reference tone
// be measured even when other program audio is playing at the same time.
func findToneSpan(samples []int16, rate int, freq float64) (timeSpan, bool) {
	frames := len(samples) / 2
	block := rate / 10
	if rate <= 0 || block < 64 || frames < block {
		return timeSpan{}, false
	}
	hann := make([]float64, block)
	cosTab := make([]float64, block)
	sinTab := make([]float64, block)
	var sumW float64
	step := 2 * math.Pi * freq / float64(rate)
	for i := 0; i < block; i++ {
		hann[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(block-1))
		a := step * float64(i)
		cosTab[i] = hann[i] * math.Cos(a)
		sinTab[i] = hann[i] * math.Sin(a)
		sumW += hann[i]
	}
	blocks := frames / block
	amps := make([]float64, blocks)
	maxAmp := 0.0
	for b := 0; b < blocks; b++ {
		var re, im float64
		base := b * block * 2
		for i := 0; i < block; i++ {
			v := float64(samples[base+i*2])
			re += v * cosTab[i]
			im -= v * sinTab[i]
		}
		amps[b] = 2 * math.Hypot(re, im) / sumW
		if amps[b] > maxAmp {
			maxAmp = amps[b]
		}
	}
	if maxAmp < 50 {
		return timeSpan{}, false
	}
	threshold := maxAmp * 0.25
	bestScore := -1.0
	bestStart, bestEnd := -1, -1
	for b := 0; b < blocks; {
		if amps[b] < threshold {
			b++
			continue
		}
		start, end := b, b
		score := 0.0
		for b < blocks {
			if amps[b] >= threshold {
				score += amps[b]
				end = b
				b++
				continue
			}
			if b+1 < blocks && amps[b+1] >= threshold {
				b++
				continue
			}
			break
		}
		if score > bestScore {
			bestScore, bestStart, bestEnd = score, start, end
		}
	}
	if bestStart < 0 {
		return timeSpan{}, false
	}
	return timeSpan{
		start: float64(bestStart*block) / float64(rate),
		end:   float64((bestEnd+1)*block) / float64(rate),
	}, true
}

// analyzeTones finds each tone's strongest segment in the input and measures
// the middle 70% of it on both sides. The output tone is searched within
// +-1000 ppm of the nominal frequency because the sender's clock-rate
// correction moves pitch slightly to track the receiver clock.
func analyzeTones(in, out []int16, inRate, outRate int, tones []float64) []toneResult {
	var result []toneResult
	for _, freq := range tones {
		span, ok := findToneSpan(in, inRate, freq)
		if !ok {
			result = append(result, toneResult{Freq: freq, InDB: dbfs(0), OutDB: dbfs(0)})
			continue
		}
		margin := 0.15 * (span.end - span.start)
		start := span.start + margin
		end := span.end - margin
		inAmp := toneAmplitudeRange(in, inRate, freq, start, end)
		bestFreq, outAmp := peakTone(out, outRate, freq, start, end)
		r := toneResult{
			Freq:    freq,
			InDB:    dbfs(inAmp),
			OutDB:   dbfs(outAmp),
			Present: inAmp > presentAmplitude,
		}
		if r.Present {
			r.OutShiftPPM = (bestFreq/freq - 1) * 1e6
		}
		r.Response = r.OutDB - r.InDB
		result = append(result, r)
	}
	return result
}

// peakTone searches +-1000 ppm around center for the strongest output tone.
func peakTone(samples []int16, rate int, center, startSec, endSec float64) (float64, float64) {
	bestFreq := center
	bestAmp := toneAmplitudeRange(samples, rate, center, startSec, endSec)
	for k := -20; k <= 20; k++ {
		if k == 0 {
			continue
		}
		f := center * (1 + float64(k)*50e-6)
		amp := toneAmplitudeRange(samples, rate, f, startSec, endSec)
		if amp > bestAmp {
			bestAmp, bestFreq = amp, f
		}
	}
	return bestFreq, bestAmp
}

// replayPCM feeds deterministic pseudo-random stereo audio through the
// production pipeline with SAUNDO_PCM_DUMP pointed at prefix, and returns the
// resulting dump base path. A fresh prefix is required so the instance number
// is unambiguous.
func replayPCM(rate int, prefix string, blocks int) (string, error) {
	if rate <= 0 || blocks <= 0 {
		return "", fmt.Errorf("bad replay rate or block count")
	}
	if dir := filepath.Dir(prefix); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	old, had := os.LookupEnv("SAUNDO_PCM_DUMP")
	if err := os.Setenv("SAUNDO_PCM_DUMP", prefix); err != nil {
		return "", err
	}
	defer func() {
		if had {
			_ = os.Setenv("SAUNDO_PCM_DUMP", old)
		} else {
			_ = os.Unsetenv("SAUNDO_PCM_DUMP")
		}
	}()
	total := blocks * 352 * rate / outputRate
	if rate != outputRate {
		total += 4096
	}
	src := make([]int16, total*2)
	seed := uint32(0x9e3779b9)
	for i := range src {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		src[i] = int16(seed)
	}
	p := resample.NewPipeline(rate)
	p.SetRate(float64(rate))
	next := 0
	pull := func(dst []int16) int {
		n := copy(dst, src[next:])
		next += n
		return n
	}
	out := make([]int16, 352*2)
	for i := 0; i < blocks; i++ {
		p.Resample(out, pull)
	}
	p.Close()
	matches, err := filepath.Glob(prefix + ".*.in.raw")
	if err != nil || len(matches) != 1 {
		return "", fmt.Errorf("expected one dump at %s.*, found %v (%v)", prefix, matches, err)
	}
	return strings.TrimSuffix(matches[0], ".in.raw"), nil
}

func writeToneWAV(path string, rate int, tones []float64, seconds, amplitude float64) error {
	const gapSeconds = 0.15
	perTone := int(seconds * float64(rate))
	gap := int(gapSeconds * float64(rate))
	fade := int(0.01 * float64(rate))
	total := len(tones) * (perTone + gap)
	data := make([]byte, total*4)
	pos := 0
	for _, freq := range tones {
		for i := 0; i < perTone; i++ {
			env := 1.0
			if i < fade {
				env = float64(i) / float64(fade)
			} else if rem := perTone - i; rem < fade {
				env = float64(rem) / float64(fade)
			}
			v := int16(math.Round(amplitude * env * math.Sin(2*math.Pi*freq*float64(i)/float64(rate))))
			binary.LittleEndian.PutUint16(data[pos:], uint16(v))
			binary.LittleEndian.PutUint16(data[pos+2:], uint16(v))
			pos += 4
		}
		pos += gap * 4
	}
	header := make([]byte, 44)
	copy(header[0:], "RIFF")
	binary.LittleEndian.PutUint32(header[4:], uint32(36+len(data)))
	copy(header[8:], "WAVE")
	copy(header[12:], "fmt ")
	binary.LittleEndian.PutUint32(header[16:], 16)
	binary.LittleEndian.PutUint16(header[20:], 1)
	binary.LittleEndian.PutUint16(header[22:], 2)
	binary.LittleEndian.PutUint32(header[24:], uint32(rate))
	binary.LittleEndian.PutUint32(header[28:], uint32(rate*4))
	binary.LittleEndian.PutUint16(header[32:], 4)
	binary.LittleEndian.PutUint16(header[34:], 16)
	copy(header[36:], "data")
	binary.LittleEndian.PutUint32(header[40:], uint32(len(data)))
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	return os.WriteFile(path, append(header, data...), 0o644)
}
