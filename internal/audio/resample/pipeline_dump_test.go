package resample

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"saundo/internal/pcmdump"
)

func readInt16s(t *testing.T, path string) []int16 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int16, len(data)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(data[i*2:]))
	}
	return out
}

func dumpFiles(t *testing.T, prefix string) (inPath, outPath, metaPath string) {
	t.Helper()
	for _, suffix := range []string{".in.raw", ".out.raw", ".json"} {
		matches, err := filepath.Glob(prefix + ".*" + suffix)
		if err != nil || len(matches) != 1 {
			t.Fatalf("glob %s = %v, %v", suffix, matches, err)
		}
		switch suffix {
		case ".in.raw":
			inPath = matches[0]
		case ".out.raw":
			outPath = matches[0]
		default:
			metaPath = matches[0]
		}
	}
	return inPath, outPath, metaPath
}

func TestPCMDumpDirectIsBitExact(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "pcm")
	t.Setenv("SAUNDO_PCM_DUMP", prefix)
	p := NewPipeline(44100)
	p.SetRate(44100)
	const blocks = 10
	src := make([]int16, 352*blocks*2)
	for i := range src {
		src[i] = int16((i*31)%50000 - 25000)
	}
	next := 0
	pull := func(dst []int16) int {
		n := copy(dst, src[next:])
		next += n
		return n
	}
	out := make([]int16, 352*2)
	for i := 0; i < blocks; i++ {
		if got := p.Resample(out, pull); got != 352 {
			t.Fatalf("block %d produced %d", i, got)
		}
	}
	p.Close()
	inPath, outPath, metaPath := dumpFiles(t, prefix)
	dumpedIn := readInt16s(t, inPath)
	dumpedOut := readInt16s(t, outPath)
	want := src[:352*blocks*2]
	if len(dumpedIn) != len(want) {
		t.Fatalf("dumped input has %d samples, want %d", len(dumpedIn), len(want))
	}
	if len(dumpedOut) != len(want) {
		t.Fatalf("dumped output has %d samples, want %d", len(dumpedOut), len(want))
	}
	for i := range want {
		if dumpedIn[i] != want[i] {
			t.Fatalf("dumped input sample %d = %d, want %d", i, dumpedIn[i], want[i])
		}
		if dumpedOut[i] != dumpedIn[i] {
			t.Fatalf("dumped output sample %d = %d, input %d (not bit-exact)", i, dumpedOut[i], dumpedIn[i])
		}
	}
	var m pcmdump.Meta
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.InputRate != 44100 || m.Mode != "direct" || m.Fallback {
		t.Fatalf("metadata = %+v", m)
	}
}

// TestPCMDumpReopensOnRateChange pins the dump's single-rate contract: a
// capture-rate change closes the old dump and opens a fresh one at the new
// rate instead of appending both rates to one input file.
func TestPCMDumpReopensOnRateChange(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "pcm")
	t.Setenv("SAUNDO_PCM_DUMP", prefix)
	p := NewPipeline(44100)
	p.SetRate(44100)
	src := constantSource(44100, 3000, -3000)
	out := make([]int16, 352*2)
	if got := p.Resample(out, src.pull); got != 352 {
		t.Fatalf("first block produced %d", got)
	}
	p.SetInputRate(48000)
	p.SetRate(48000)
	src2 := constantSource(48000, 3000, -3000)
	if got := p.Resample(out, src2.pull); got != 352 {
		t.Fatalf("second block produced %d", got)
	}
	p.Close()
	matches, err := filepath.Glob(prefix + ".*.in.raw")
	if err != nil || len(matches) != 2 {
		t.Fatalf("input dumps = %v, %v; want two files, one per rate", matches, err)
	}
	for _, path := range matches {
		metaPath := path[:len(path)-len(".in.raw")] + ".json"
		data, err := os.ReadFile(metaPath)
		if err != nil {
			t.Fatal(err)
		}
		var m pcmdump.Meta
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		if m.InputRate != 44100 && m.InputRate != 48000 {
			t.Fatalf("metadata input rate = %d", m.InputRate)
		}
	}
}

func TestPCMDumpSincRecordsSourceAndOutput(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "pcm")
	t.Setenv("SAUNDO_PCM_DUMP", prefix)
	p := NewPipeline(48000)
	p.SetRate(48000)
	src := make([]int16, 48000*2)
	for i := range src {
		src[i] = 1200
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
			t.Fatalf("block %d produced %d", i, got)
		}
		for j, v := range out {
			if v != 1200 {
				t.Fatalf("output block %d sample %d = %d, want 1200", i, j, v)
			}
		}
	}
	p.Close()
	inPath, outPath, metaPath := dumpFiles(t, prefix)
	if got := len(readInt16s(t, inPath)); got == 0 || got%2 != 0 {
		t.Fatalf("input dump has %d samples", got)
	}
	if got := len(readInt16s(t, outPath)); got != 352*10*2 {
		t.Fatalf("output dump has %d samples, want %d", got, 352*10*2)
	}
	var m pcmdump.Meta
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.InputRate != 48000 || m.Mode != "sinc" || m.Fallback {
		t.Fatalf("metadata = %+v", m)
	}
}
