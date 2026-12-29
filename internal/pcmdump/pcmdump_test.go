package pcmdump

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestOpenDoesNotOverwriteAPriorCapture pins the restart case: the sequence
// restarts with the process, so Open must skip a name an earlier run left on
// disk instead of truncating that capture.
func TestOpenDoesNotOverwriteAPriorCapture(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "pcm")
	t.Setenv("SAUNDO_PCM_DUMP", prefix)
	old := filepath.Join(dir, "pcm.1.in.raw")
	if err := os.WriteFile(old, []byte{1, 2, 3, 4}, 0o644); err != nil {
		t.Fatal(err)
	}
	sequence.Store(0)
	d := Open(48000, 44100, "sinc")
	if d == nil {
		t.Fatal("Open returned nil")
	}
	d.Close()
	kept, err := os.ReadFile(old)
	if err != nil || len(kept) != 4 {
		t.Fatalf("prior capture = %v, %v; want its four bytes intact", kept, err)
	}
	matches, err := filepath.Glob(prefix + ".*.in.raw")
	if err != nil || len(matches) != 2 {
		t.Fatalf("input files = %v, %v; want the prior and a new one", matches, err)
	}
}

func TestOpenIsNilWithoutEnv(t *testing.T) {
	t.Setenv("SAUNDO_PCM_DUMP", "")
	if d := Open(48000, 44100, "sinc"); d != nil {
		t.Fatal("Open created a dump without SAUNDO_PCM_DUMP")
	}
}

func TestDumpWritesSamplesAndMetadata(t *testing.T) {
	dir := t.TempDir()
	prefix := filepath.Join(dir, "pcm")
	t.Setenv("SAUNDO_PCM_DUMP", prefix)
	d := Open(48000, 44100, "sinc")
	if d == nil {
		t.Fatal("Open returned nil with SAUNDO_PCM_DUMP set")
	}
	// Input: pull returns four samples twice.
	left := []int16{1, -2, 3, -4, 5, -6, 7, -8}
	next := 0
	pull := d.WrapInput(func(dst []int16) int {
		n := copy(dst, left[next:])
		next += n
		return n
	})
	buf := make([]int16, 8)
	pull(buf)
	pull(buf)
	// Output: one 352-frame block.
	out := make([]int16, 352*2)
	for i := range out {
		out[i] = int16(i%200 - 100)
	}
	d.WriteOutput(out)
	d.Update("direct", true, 2, 3)
	d.Close()

	var inPath, outPath, metaPath string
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
	raw, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != len(left)*2 {
		t.Fatalf("input raw = %d bytes, want %d", len(raw), len(left)*2)
	}
	for i, want := range left {
		if got := int16(binary.LittleEndian.Uint16(raw[i*2:])); got != want {
			t.Fatalf("input sample %d = %d, want %d", i, got, want)
		}
	}
	raw, err = os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != len(out)*2 {
		t.Fatalf("output raw = %d bytes, want %d", len(raw), len(out)*2)
	}
	for i, want := range out {
		if got := int16(binary.LittleEndian.Uint16(raw[i*2:])); got != want {
			t.Fatalf("output sample %d = %d, want %d", i, got, want)
		}
	}
	data, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.InputRate != 48000 || m.OutputRate != 44100 || m.Mode != "direct" || !m.Fallback {
		t.Fatalf("metadata = %+v", m)
	}
	if m.SlipsInsert != 2 || m.SlipsDelete != 3 {
		t.Fatalf("slips = %d/%d, want 2/3", m.SlipsInsert, m.SlipsDelete)
	}
	if m.FramesIn != 4 || m.FramesOut != 352 {
		t.Fatalf("frames = %d/%d, want 4/352", m.FramesIn, m.FramesOut)
	}
}
