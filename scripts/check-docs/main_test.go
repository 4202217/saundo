package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// seed builds a tree with the roots markdownFiles expects, so a test isolates
// one claim instead of tripping the setup check.
func seed(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	base := map[string]string{
		"README.md": "# readme\n",
	}
	for rel, src := range files {
		base[rel] = src
	}
	for _, must := range []string{"AGENTS.md", "docs/.keep.md", ".claude/.keep.md"} {
		if _, ok := base[must]; !ok {
			base[must] = "# keep\n"
		}
	}
	for rel, src := range base {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestCleanTreePasses(t *testing.T) {
	root := seed(t, map[string]string{
		"docs/a.md":                         "See [b](b.md) and `internal/airplay/device`. Also `internal/airplay/device.Features`.\n",
		"docs/b.md":                         "# b\n",
		"internal/airplay/device/device.go": "package device\ntype Features struct{}\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("clean tree: %v", err)
	}
}

func TestBrokenLinkFails(t *testing.T) {
	root := seed(t, map[string]string{"docs/a.md": "See [gone](missing.md).\n"})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "missing.md, which does not exist") {
		t.Fatalf("broken link = %v, want a stale link", err)
	}
}

func TestExternalAndAnchorLinksPass(t *testing.T) {
	root := seed(t, map[string]string{
		"docs/a.md": "[web](https://example.com/x) [mail](mailto:a@b) [here](#top) [self](a.md#top)\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("external links: %v", err)
	}
}

func TestMissingPathFails(t *testing.T) {
	root := seed(t, map[string]string{"docs/a.md": "The seam lives in `internal/gone/file.go`.\n"})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "internal/gone/file.go") {
		t.Fatalf("missing path = %v, want a stale path", err)
	}
}

func TestRenamedSymbolFails(t *testing.T) {
	root := seed(t, map[string]string{
		"docs/a.md":                         "The gate is `internal/airplay/device.Features`.\n",
		"internal/airplay/device/device.go": "package device\ntype Renamed struct{}\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "device.Features") {
		t.Fatalf("renamed symbol = %v, want a stale symbol", err)
	}
}

func TestGeneratedPathPasses(t *testing.T) {
	root := seed(t, map[string]string{
		"docs/a.md": "The adapter lands in `cmd/saundo/resources/darwin-arm64/adapter`.\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("generated path: %v", err)
	}
}

func TestMissingRootIsASetupError(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(root); err == nil {
		t.Fatal("missing roots = nil, want a setup error")
	}
}

// TestNestedCheckoutIsSkipped pins the worktree case: a checkout living under
// a root carries its own copy of the documents, and those copies are not
// claims this tree makes.
func TestNestedCheckoutIsSkipped(t *testing.T) {
	root := seed(t, map[string]string{
		".claude/worktrees/w/docs/verification.md": "# 中文\n",
	})
	if err := os.WriteFile(filepath.Join(root, ".claude/worktrees/w/.git"), []byte("gitdir: elsewhere\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(root); err != nil {
		t.Fatalf("nested checkout: %v", err)
	}
}

func TestMissingFileNameFails(t *testing.T) {
	root := seed(t, map[string]string{
		"docs/a.md":             "The seam is `capture_windows.go`.\n",
		"internal/c/x.go":       "package c\n",
		"internal/c/y_other.go": "package c\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "capture_windows.go") {
		t.Fatalf("missing filename = %v, want a stale filename", err)
	}
}

func TestFileNameAndSuffixFamilyPass(t *testing.T) {
	root := seed(t, map[string]string{
		"docs/a.md":             "The seam is `x_other.go`; the shared file is `shared.go`.\n",
		"internal/c/x_other.go": "package c\n",
		"internal/c/shared.go":  "package c\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("filenames: %v", err)
	}
}

func TestChineseTextFails(t *testing.T) {
	root := seed(t, map[string]string{
		"docs/a.md": "The row offers 断开连接.\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "has Chinese text") {
		t.Fatalf("chinese = %v, want an English-only violation", err)
	}
}

func TestChinesePunctuationFails(t *testing.T) {
	root := seed(t, map[string]string{
		"docs/a.md": "The members join with 「 · 」 in playback order.\n",
	})
	err := run(root)
	if err == nil || !strings.Contains(err.Error(), "has Chinese text") {
		t.Fatalf("chinese punctuation = %v, want an English-only violation", err)
	}
}

func TestReadmeKeepsTheProductName(t *testing.T) {
	root := seed(t, map[string]string{
		"README.md": "# saundo · 声渡\n",
	})
	if err := run(root); err != nil {
		t.Fatalf("readme = %v, want the exempt product name", err)
	}
}
