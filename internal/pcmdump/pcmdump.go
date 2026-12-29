// Package pcmdump writes a debug tap of the sender's sample pipeline. Setting
// SAUNDO_PCM_DUMP to a path prefix enables it: each running pipeline creates
// <prefix>.<n>.in.raw (source-rate capture frames), <prefix>.<n>.out.raw (the
// 44.1 kHz frames entering the encoder) and <prefix>.<n>.json (metadata).
// Both raw files hold interleaved stereo little-endian 16-bit PCM.
//
// The tap is a diagnostic aid, off unless the environment variable is set,
// and writes synchronously on the caller's goroutine.
package pcmdump

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"
)

var sequence atomic.Uint64

// Dump is one pipeline's raw capture. It is not safe for concurrent use.
type Dump struct {
	inFile   *os.File
	outFile  *os.File
	metaPath string
	scratch  []byte

	inRate, outRate int
	framesIn        uint64
	framesOut       uint64
	lastMetaFrames  uint64
	closed          bool
	meta            Meta
}

// Meta is the sidecar JSON description.
type Meta struct {
	Format      string `json:"format"`
	InputRate   int    `json:"inputRate"`
	OutputRate  int    `json:"outputRate"`
	Mode        string `json:"mode"`
	Fallback    bool   `json:"fallback"`
	SlipsInsert uint64 `json:"slipsInsert"`
	SlipsDelete uint64 `json:"slipsDelete"`
	FramesIn    uint64 `json:"framesIn"`
	FramesOut   uint64 `json:"framesOut"`
	StartedAt   string `json:"startedAt"`
	Note        string `json:"note"`
}

// Open reads SAUNDO_PCM_DUMP and creates the files for one pipeline. It
// returns nil when the variable is unset or the files cannot be opened.
func Open(inputRate, outputRate int, mode string) *Dump {
	prefix := os.Getenv("SAUNDO_PCM_DUMP")
	if prefix == "" {
		return nil
	}
	if dir := filepath.Dir(prefix); dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	// The index restarts with each process, so skip any name a prior run left
	// behind instead of truncating that capture.
	base, inFile, outFile := "", (*os.File)(nil), (*os.File)(nil)
	for {
		candidate := fmt.Sprintf("%s.%d", prefix, sequence.Add(1))
		if fileTaken(candidate+".in.raw") || fileTaken(candidate+".out.raw") || fileTaken(candidate+".json") {
			continue
		}
		in, err := os.OpenFile(candidate+".in.raw", os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
		if err != nil {
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return nil
		}
		out, err := os.OpenFile(candidate+".out.raw", os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
		if err != nil {
			_ = in.Close()
			_ = os.Remove(candidate + ".in.raw")
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return nil
		}
		base, inFile, outFile = candidate, in, out
		break
	}
	d := &Dump{
		inFile:   inFile,
		outFile:  outFile,
		metaPath: base + ".json",
		inRate:   inputRate,
		outRate:  outputRate,
		meta: Meta{
			Format:     "s16le stereo interleaved",
			InputRate:  inputRate,
			OutputRate: outputRate,
			Mode:       mode,
			StartedAt:  time.Now().UTC().Format(time.RFC3339Nano),
			Note:       "out is the pipeline output entering the encoder, before the channel mix",
		},
	}
	d.writeMeta()
	runtime.SetFinalizer(d, (*Dump).Close)
	return d
}

func fileTaken(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Close writes a final metadata snapshot and releases the raw files. It is
// idempotent; a finalizer calls it if the owner never does.
func (d *Dump) Close() {
	if d.closed {
		return
	}
	d.closed = true
	d.writeMeta()
	if d.inFile != nil {
		_ = d.inFile.Close()
		d.inFile = nil
	}
	if d.outFile != nil {
		_ = d.outFile.Close()
		d.outFile = nil
	}
}

func (d *Dump) writeMeta() {
	d.meta.FramesIn = d.framesIn
	d.meta.FramesOut = d.framesOut
	data, _ := json.MarshalIndent(d.meta, "", "  ")
	data = append(data, '\n')
	_ = os.WriteFile(d.metaPath, data, 0o644)
	d.lastMetaFrames = d.framesOut
}

func (d *Dump) writeSamples(f *os.File, samples []int16) {
	need := len(samples) * 2
	if cap(d.scratch) < need {
		d.scratch = make([]byte, need)
	}
	buf := d.scratch[:need]
	for i, s := range samples {
		buf[i*2] = byte(s)
		buf[i*2+1] = byte(uint16(s) >> 8)
	}
	_, _ = f.Write(buf)
}

// WrapInput returns a pull wrapper that records every source sample pulled
// from the ring.
func (d *Dump) WrapInput(pull func([]int16) int) func([]int16) int {
	return func(dst []int16) int {
		n := pull(dst)
		if n > 0 {
			d.writeSamples(d.inFile, dst[:n])
			d.framesIn += uint64(n / 2)
		}
		return n
	}
}

// WriteOutput records one 44.1 kHz output block as the encoder sees it.
func (d *Dump) WriteOutput(samples []int16) {
	if len(samples) == 0 {
		return
	}
	d.writeSamples(d.outFile, samples)
	d.framesOut += uint64(len(samples) / 2)
}

// Update refreshes the dynamic metadata after a block. The sidecar is
// rewritten at most once per output second so slip and fallback state stay
// current without turning every packet into a file write.
func (d *Dump) Update(mode string, fallback bool, slipsInsert, slipsDelete uint64) {
	d.meta.Mode = mode
	d.meta.Fallback = fallback
	d.meta.SlipsInsert = slipsInsert
	d.meta.SlipsDelete = slipsDelete
	if d.framesOut-d.lastMetaFrames >= uint64(d.outRate) {
		d.writeMeta()
	}
}
