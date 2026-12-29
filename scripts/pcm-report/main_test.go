package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestToneAmplitude(t *testing.T) {
	const rate = 44100
	const freq = 1000.0
	const amp = 12000.0
	samples := make([]int16, rate*2)
	for i := 0; i < rate; i++ {
		v := int16(math.Round(amp * math.Sin(2*math.Pi*freq*float64(i)/rate)))
		samples[i*2], samples[i*2+1] = v, v
	}
	got := toneAmplitude(samples, rate, freq, 0)
	if math.Abs(got-amp)/amp > 0.01 {
		t.Fatalf("tone amplitude = %.1f, want %.1f", got, amp)
	}
	if off := toneAmplitude(samples, rate, 3000, 0); off > 20 {
		t.Fatalf("tone at 3 kHz leaked %.1f", off)
	}
}

func TestAnalyzeDetectsBitExactAndMismatch(t *testing.T) {
	const rate = 44100
	src := make([]int16, rate*2)
	for i := range src {
		src[i] = int16(i%2000 - 1000)
	}
	a := analyze(src, src, rate, rate, nil, 0)
	if a.Mismatches != 0 || a.MaxDiff != 0 || a.FirstMismatch != -1 {
		t.Fatalf("identical stream reported mismatches: %+v", a)
	}
	changed := append([]int16(nil), src...)
	changed[100] = src[100] + 7
	a = analyze(src, changed, rate, rate, nil, 0)
	if a.Mismatches != 1 || a.MaxDiff != 7 || a.FirstMismatch != 100 {
		t.Fatalf("single change reported %+v", a)
	}
}

func TestSegmentsMeasureToneResponse(t *testing.T) {
	const rate = 48000
	const inAmp = 16000.0
	const wantDB = -0.11
	outAmp := inAmp * math.Pow(10, wantDB/20)
	const perTone = rate / 2
	const gap = rate / 5
	total := 2 * (perTone + gap)
	in := make([]int16, total*2)
	out := make([]int16, total*2)
	tones := []float64{1000, 20000}
	for k, freq := range tones {
		base := k * (perTone + gap)
		for i := 0; i < perTone; i++ {
			s := math.Sin(2 * math.Pi * freq * float64(i) / rate)
			vin := int16(math.Round(inAmp * s))
			vout := int16(math.Round(outAmp * s))
			in[(base+i)*2], in[(base+i)*2+1] = vin, vin
			out[(base+i)*2], out[(base+i)*2+1] = vout, vout
		}
	}
	res := analyzeTones(in, out, rate, rate, tones)
	if len(res) != len(tones) {
		t.Fatalf("got %d tone results, want %d", len(res), len(tones))
	}
	for i, r := range res {
		if !r.Present {
			t.Fatalf("tone %d missing: %+v", i, r)
		}
		if math.Abs(r.Response-wantDB) > 0.05 {
			t.Fatalf("tone %.0f Hz response = %.3f dB, want %.2f dB", r.Freq, r.Response, wantDB)
		}
	}
	absent := analyzeTones(in, out, rate, rate, []float64{13500})
	if len(absent) != 1 || absent[0].Present {
		t.Fatalf("absent tone reported present: %+v", absent)
	}
}

func TestAnalyzeMeasuresToneResponse(t *testing.T) {
	const rate = 44100
	const freq = 20000.0
	const inAmp = 16000.0
	const wantDB = -0.11
	outAmp := inAmp * math.Pow(10, wantDB/20)
	in := make([]int16, rate*2)
	out := make([]int16, rate*2)
	for i := 0; i < rate; i++ {
		s := math.Sin(2 * math.Pi * freq * float64(i) / rate)
		vin := int16(math.Round(inAmp * s))
		vout := int16(math.Round(outAmp * s))
		in[i*2], in[i*2+1] = vin, vin
		out[i*2], out[i*2+1] = vout, vout
	}
	a := analyze(in, out, rate, rate, []float64{freq}, 0)
	if len(a.Tones) != 1 || !a.Tones[0].Present {
		t.Fatalf("tone missing: %+v", a.Tones)
	}
	if got := a.Tones[0].Response; math.Abs(got-wantDB) > 0.05 {
		t.Fatalf("measured response = %.3f dB, want %.2f dB", got, wantDB)
	}
	// The clock-rate correction shifts the output pitch slightly; the
	// response must measure the true amplitude, not collapse at the nominal
	// frequency across a long window.
	shift := -350.0
	shifted := make([]int16, rate*2)
	for i := 0; i < rate; i++ {
		s := math.Sin(2 * math.Pi * freq * (1 + shift*1e-6) * float64(i) / rate)
		v := int16(math.Round(inAmp * s))
		shifted[i*2], shifted[i*2+1] = v, v
	}
	res := analyzeTones(in, shifted, rate, rate, []float64{freq})
	if len(res) != 1 || !res[0].Present {
		t.Fatalf("shifted tone missing: %+v", res)
	}
	if math.Abs(res[0].Response) > 0.05 {
		t.Fatalf("shifted tone response = %.3f dB, want 0", res[0].Response)
	}
	if math.Abs(res[0].OutShiftPPM-shift) > 60 {
		t.Fatalf("measured pitch shift = %.0f ppm, want about %.0f", res[0].OutShiftPPM, shift)
	}
}

func TestWriteToneWAVWritesPlayableHeader(t *testing.T) {
	path := t.TempDir() + "/tones.wav"
	if err := writeToneWAV(path, 48000, []float64{1000, 20000}, 0.05, 16000); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		t.Fatalf("bad WAV magic")
	}
	if rate := binary.LittleEndian.Uint32(data[24:28]); rate != 48000 {
		t.Fatalf("WAV rate = %d, want 48000", rate)
	}
	if bits := binary.LittleEndian.Uint16(data[34:36]); bits != 16 {
		t.Fatalf("WAV bits = %d, want 16", bits)
	}
	payload := binary.LittleEndian.Uint32(data[40:44])
	if int(payload) != len(data)-44 {
		t.Fatalf("WAV payload = %d, want %d", payload, len(data)-44)
	}
}

func TestReplayDirectProducesBitExactDump(t *testing.T) {
	t.Setenv("SAUNDO_PCM_DUMP", "")
	base, err := replayPCM(44100, filepath.Join(t.TempDir(), "replay"), 4)
	if err != nil {
		t.Fatal(err)
	}
	in, err := readRaw(base + ".in.raw")
	if err != nil {
		t.Fatal(err)
	}
	out, err := readRaw(base + ".out.raw")
	if err != nil {
		t.Fatal(err)
	}
	if len(in) == 0 || len(in) != len(out) {
		t.Fatalf("in %d samples, out %d samples", len(in), len(out))
	}
	for i := range in {
		if in[i] != out[i] {
			t.Fatalf("sample %d = %d, want %d", i, out[i], in[i])
		}
	}
}

func TestParseTonesRejectsBadInput(t *testing.T) {
	if _, err := parseTones("1000,abc"); err == nil {
		t.Fatal("parseTones accepted a non-numeric tone")
	}
	if _, err := parseTones("1000,-5"); err == nil {
		t.Fatal("parseTones accepted a negative tone")
	}
	got, err := parseTones(" 1000 , 20000 ")
	if err != nil || len(got) != 2 || got[0] != 1000 || got[1] != 20000 {
		t.Fatalf("parseTones = %v, %v", got, err)
	}
}
