package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func seed(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "go.mod", "module saundo\n")
	for rel, src := range files {
		write(t, root, rel, src)
	}
	return root
}

func write(t *testing.T, root, rel, src string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCleanTreePasses(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/app/app.go":               "package app\nimport \"github.com/egoist/mygo\"\nvar _ = mygo.Window{}\n",
		"internal/engine/engine.go":         "package engine\nimport \"time\"\nfunc Run() { t := time.NewTimer(time.Second); t.Stop(); ch := make(chan struct{}, 1); _ = ch }\n",
		"internal/airplay/sender/sender.go": "package sender\nfunc Start() {}\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("clean tree: %v", err)
	}
}

func TestGoroutineInSansIOPackage(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/sender/sender.go": "package sender\nfunc Start() { go func() {}() }\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "sans-I/O and owns no threads") {
		t.Fatalf("goroutine leak = %v, want a sans-I/O violation", err)
	}
}

func TestGoroutineOutsideSansIOAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nfunc Start() { go func() {}() }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("engine goroutine = %v, want no violation", err)
	}
}

func TestTimeAfterBanned(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nimport \"time\"\nfunc Wait() { <-time.After(time.Second) }\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "time.After cannot be stopped") {
		t.Fatalf("time.After = %v, want a timer violation", err)
	}
}

func TestTimeNewTimerAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nimport \"time\"\nfunc Wait() { t := time.NewTimer(time.Second); defer t.Stop(); <-t.C }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("time.NewTimer = %v, want no violation", err)
	}
}

func TestUnbufferedDataChannelBanned(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nfunc Run() { ch := make(chan int); _ = ch }\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "data channel with no capacity") {
		t.Fatalf("unbuffered channel = %v, want a channel violation", err)
	}
}

func TestChannelTypeAliasBanned(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\ntype events chan int\nfunc Run() { ch := make(events); _ = ch }\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "through the named channel type events") {
		t.Fatalf("channel alias = %v, want a channel violation", err)
	}
}

func TestChannelTypeAliasInAnotherFileBanned(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/types.go": "package engine\ntype events chan int\n",
		"internal/engine/run.go":   "package engine\nfunc Run() { ch := make(events); _ = ch }\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "through the named channel type events") {
		t.Fatalf("cross-file channel alias = %v, want a channel violation", err)
	}
}

func TestChannelTypeAliasInAnotherFileWithCapacityAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/types.go": "package engine\ntype events chan int\n",
		"internal/engine/run.go":   "package engine\nfunc Run() { ch := make(events, 8); _ = ch }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("cross-file alias with capacity: %v", err)
	}
}

func TestChannelTypeNamesStayInTheirPackage(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/types.go":     "package engine\ntype events chan int\n",
		"internal/airplay/sender/s.go": "package sender\ntype events map[string]int\nfunc Run() { ch := make(events); _ = ch }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("a channel type in another package leaked into this one: %v", err)
	}
}

func TestChannelAliasWithCapacityAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\ntype events chan int\nfunc Run() { ch := make(events, 8); _ = ch }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("aliased channel with capacity: %v", err)
	}
}

func TestAfterFuncBannedInSansIOPackage(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/sender/sender.go": "package sender\nimport \"time\"\nfunc Start() { _ = time.AfterFunc(time.Second, func() {}) }\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "starts a goroutine") {
		t.Fatalf("AfterFunc = %v, want a sans-I/O violation", err)
	}
}

func TestAfterFuncOutsideSansIOAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nimport \"time\"\nfunc Start() { _ = time.AfterFunc(time.Second, func() {}) }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("engine AfterFunc = %v, want no violation", err)
	}
}

func TestSleepBannedInSansIOPackage(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/sender/sender.go": "package sender\nimport \"time\"\nfunc Wait() { time.Sleep(time.Second) }\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "time.Sleep") {
		t.Fatalf("sans-I/O sleep = %v, want a sleep violation", err)
	}
}

func TestSleepOutsideSansIOAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nimport \"time\"\nfunc Backoff() { time.Sleep(time.Second) }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("engine sleep = %v, want no violation", err)
	}
}

func TestSignalChannelAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nfunc Run() { ch := make(chan struct{}); _ = ch }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("signal channel = %v, want no violation", err)
	}
}

func TestTestsMayUseTimeAfter(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine_test.go": "package engine\nimport \"time\"\nfunc wait() { <-time.After(time.Second) }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("test timer = %v, want no violation", err)
	}
}

func TestMygoImportOutsideUI(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nimport \"github.com/egoist/mygo\"\nvar _ = mygo.Window{}\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "internal/engine/engine.go imports github.com/egoist/mygo") {
		t.Fatalf("mygo leak = %v, want an import violation", err)
	}
}

func TestAppImportOutsideCmd(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nimport \"saundo/internal/app\"\nvar _ = app.Main\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "imports saundo/internal/app") {
		t.Fatalf("app leak = %v, want an import violation", err)
	}
}

func TestEngineImportedFromLowerLayer(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/sender/sender.go": "package sender\nimport \"saundo/internal/engine\"\nvar _ = engine.New\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "imports saundo/internal/engine") {
		t.Fatalf("engine leak = %v, want an import violation", err)
	}
}

func TestTestFilesKeepTheImportRule(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine_test.go": "package engine\nimport \"saundo/internal/app\"\nvar _ = app.Main\n",
	})
	if err := run(root); err == nil {
		t.Fatal("an engine test importing app passed; the seam applies to tests too")
	}
}

func TestDirectModuleMustBeAllowed(t *testing.T) {
	root := seed(t, nil)
	write(t, root, "go.mod", "module saundo\n\ngo 1.27.3\n\nrequire github.com/grandcat/zeroconf v1.0.0\n")
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "github.com/grandcat/zeroconf") {
		t.Fatalf("unlisted direct dependency = %v, want a module violation", err)
	}
}

func TestAllowedDirectModulePasses(t *testing.T) {
	root := seed(t, nil)
	write(t, root, "go.mod", "module saundo\n\ngo 1.27.3\n\nrequire github.com/hashicorp/mdns v1.0.7\n")
	if err := run(root); err != nil {
		t.Fatalf("allowed direct dependency: %v", err)
	}
}

func TestIndirectModuleNeedsNoAllowlist(t *testing.T) {
	root := seed(t, nil)
	write(t, root, "go.mod", "module saundo\n\ngo 1.27.3\n\nrequire github.com/grandcat/zeroconf v1.0.0 // indirect\n")
	if err := run(root); err != nil {
		t.Fatalf("indirect dependency: %v", err)
	}
}

func TestMissingGoModFailsClosed(t *testing.T) {
	root := seed(t, nil)
	if err := os.Remove(filepath.Join(root, "go.mod")); err != nil {
		t.Fatal(err)
	}
	if err := run(root); err == nil {
		t.Fatal("a missing go.mod passed; the dependency gate must fail closed")
	}
}

func TestDiscardedAssertionOkBanned(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/crypto/bplist.go": "package crypto\nfunc decode(v any) string {\n\tkey, _ := v.(string)\n\treturn key\n}\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "discards the ok from a type assertion") {
		t.Fatalf("discarded ok = %v, want an unknown-not-empty violation", err)
	}
}

func TestDiscardedAssertionOkInBothBlanksBanned(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/crypto/bplist.go": "package crypto\nfunc decode(v any) {\n\t_, _ = v.(string)\n}\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "discards the ok from a type assertion") {
		t.Fatalf("both blanks = %v, want an unknown-not-empty violation", err)
	}
}

func TestHandledAssertionOkAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/crypto/bplist.go": "package crypto\nimport \"fmt\"\nfunc decode(v any) (string, error) {\n\tkey, ok := v.(string)\n\tif !ok {\n\t\treturn \"\", fmt.Errorf(\"key is not a string\")\n\t}\n\treturn key, nil\n}\n",
		"internal/engine/engine.go":         "package engine\nfunc decode(v any) string {\n\treturn v.(string)\n}\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("handled ok = %v, want no violation", err)
	}
}

func TestTypeSwitchAssertionAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/crypto/bplist.go": "package crypto\nfunc decode(v any) string {\n\tswitch x := v.(type) {\n\tcase string:\n\t\treturn x\n\tdefault:\n\t\treturn \"\"\n\t}\n}\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("type switch = %v, want no violation", err)
	}
}

func TestCgoImportBanned(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/capture/capture_windows.go": "package capture\n\n// #include <windows.h>\nimport \"C\"\n\nfunc Start() {}\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "imports C; the build is pure Go") {
		t.Fatalf("cgo import = %v, want a cgo violation", err)
	}
}

func TestHostImportInSansIOPackageBanned(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/airplay/sender/sender.go": "package sender\nimport \"net\"\nfunc Dial() { _, _ = net.Dial(\"tcp\", \"192.0.2.1:7000\") }\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "but it is sans-I/O") {
		t.Fatalf("host import = %v, want a sans-I/O violation", err)
	}
}

func TestHostImportOutsideSansIOAllowed(t *testing.T) {
	root := seed(t, map[string]string{
		"internal/engine/engine.go": "package engine\nimport \"net\"\nfunc Dial() { _, _ = net.Dial(\"tcp\", \"192.0.2.1:7000\") }\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("engine import = %v, want no violation", err)
	}
}
