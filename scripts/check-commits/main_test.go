package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGoodMessagePasses(t *testing.T) {
	for _, c := range []struct{ subject, body string }{
		{"sender: a lost timeline counts its drops", "Why it matters.\n\nChecks: go test ./... green\n"},
		{"build: release 0.6.8", "Checks: mingw32-make check green\nNot run: live test.\n"},
	} {
		if v := checkMessage(c.subject, c.body); len(v) != 0 {
			t.Errorf("%q: %v, want no violation", c.subject, v)
		}
	}
}

func TestBadSubjectFails(t *testing.T) {
	v := checkMessage("fixed the thing", "Checks: none\n")
	if len(v) != 1 || !strings.Contains(v[0], "`<area>: <what is now true>`") {
		t.Fatalf("v = %v, want a subject violation", v)
	}
}

func TestUnknownAreaFails(t *testing.T) {
	v := checkMessage("wibble: something is true", "Checks: none\n")
	if len(v) != 1 || !strings.Contains(v[0], `area "wibble"`) {
		t.Fatalf("v = %v, want an area violation", v)
	}
}

func TestMissingChecksFails(t *testing.T) {
	v := checkMessage("engine: a target is dropped", "A body with no fields.\n")
	if len(v) != 1 || !strings.Contains(v[0], "no `Checks:` line") {
		t.Fatalf("v = %v, want a Checks violation", v)
	}
}

func TestLongSubjectIsNotJudged(t *testing.T) {
	// The repository never set a length cap, so the gate does not invent one.
	subject := "engine: " + strings.Repeat("x", 90)
	if v := checkMessage(subject, "Checks: none\n"); len(v) != 0 {
		t.Fatalf("v = %v, want no violation", v)
	}
}

func TestRunChecksTheRange(t *testing.T) {
	dir := t.TempDir()
	mustGit(t, dir, "init", "-q")
	commit(t, dir, "docs: the first record", "Checks: none\n")
	commit(t, dir, "no area here", "Checks: none\n")

	if err := run(dir, "HEAD"); err == nil || !strings.Contains(err.Error(), "no area here") {
		t.Fatalf("tip = %v, want the bad tip reported", err)
	}
	err := run(dir, "HEAD~1..HEAD~0")
	if err == nil || !strings.Contains(err.Error(), "no area here") {
		t.Fatalf("range = %v, want the bad commit reported", err)
	}
	if err := run(dir, "HEAD~1"); err != nil {
		t.Fatalf("good tip = %v, want no violation", err)
	}
}

func commit(t *testing.T, dir, subject, body string) {
	t.Helper()
	msg := filepath.Join(t.TempDir(), "msg")
	if err := os.WriteFile(msg, []byte(subject+"\n\n"+body), 0o600); err != nil {
		t.Fatal(err)
	}
	mustGit(t, dir, "-c", "user.name=Test", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-F", msg)
}

func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}
