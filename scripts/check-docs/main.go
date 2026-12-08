// Command check-docs keeps the agent-facing prose honest. It checks three
// mechanical claims: every relative markdown link in the documents an agent
// reads resolves, every repository path written in backticks exists, and a
// package-qualified citation (`internal/airplay/alac.EncodeUncompressed`)
// names a symbol that package still declares. It skips a path git ignores,
// because that path is a build output rather than a claim about the tree. It
// does not judge prose, dates, or anchors: a moved file or a renamed symbol is
// the failure it catches, because a code map that cites a dead path reads as
// authoritative while being wrong.
//
// CHANGELOG.md is out of scope: history names paths as they were. site/README
// belongs to the landing page, not to this tree.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// roots are the markdown trees an agent may read. Each entry is walked
// recursively; a file outside them (history, generated notes) is not judged.
var roots = []string{"AGENTS.md", "README.md", "docs", ".claude"}

// generatedPaths are build outputs the documents may cite. They are gitignored
// and exist only after a build, so the checker cannot stat them. A new entry
// here is a deliberate claim that the path is produced, not tracked.
var generatedPaths = []string{
	"cmd/saundo/build/",
	"cmd/saundo/resources/darwin-arm64/adapter",
	"native/mediaremote-adapter/build/",
}

// linkPattern matches an inline markdown link target. The optional title is
// accepted and ignored.
var linkPattern = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)

// pathPattern matches a backticked repository path. Only the top-level
// directories that hold tracked code are judged, so a backticked Go import or
// a shell command is not mistaken for a path.
var pathPattern = regexp.MustCompile("`((?:internal|cmd|scripts|native|resources)/[A-Za-z0-9_./-]+)`")

// filenamePattern matches a bare Go filename, the form a seam table uses when
// it names one file per platform. A leading underscore marks a suffix family
// such as `_other.go`, which is a pattern rather than a file.
var filenamePattern = regexp.MustCompile("`([A-Za-z0-9][A-Za-z0-9_.-]*\\.go)`")

func main() {
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "check-docs:", err)
		os.Exit(2)
	}
	if err := run(root); err != nil {
		fmt.Fprintln(os.Stderr, "check-docs:", err)
		os.Exit(1)
	}
	fmt.Println("check-docs: links and cited paths resolve")
}

func run(root string) error {
	files, err := markdownFiles(root)
	if err != nil {
		return err
	}
	c := &checker{root: root, symbols: map[string]map[string]bool{}}
	names, err := goFileNames(root)
	if err != nil {
		return err
	}
	var violations []string
	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			return err
		}
		violations = append(violations, c.checkLinks(rel, string(data))...)
		violations = append(violations, c.checkPaths(rel, string(data))...)
		violations = append(violations, checkFileNames(rel, string(data), names)...)
		violations = append(violations, checkEnglish(rel, string(data))...)
	}
	if len(violations) > 0 {
		sort.Strings(violations)
		return fmt.Errorf("stale documentation references:\n  %s", strings.Join(violations, "\n  "))
	}
	return nil
}

// checker caches the symbols each package declares, so a package cited by
// several documents is parsed once.
type checker struct {
	root    string
	symbols map[string]map[string]bool
}

// markdownFiles returns every markdown file under roots, as slash paths
// relative to root. A root that does not exist is a setup error: a renamed
// directory must not silently empty the check.
func markdownFiles(root string) ([]string, error) {
	var out []string
	for _, entry := range roots {
		p := filepath.Join(root, entry)
		info, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", entry, err)
		}
		if !info.IsDir() {
			out = append(out, entry)
			continue
		}
		err = filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") && path != p {
					return filepath.SkipDir
				}
				// A nested checkout (a git worktree or clone inside the
				// tree) carries its own copy of the documents; its files
				// are not claims this tree makes.
				if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(strings.ToLower(path), ".md") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			out = append(out, filepath.ToSlash(rel))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	sort.Strings(out)
	return out, nil
}

// checkLinks reports a relative link whose target does not exist. An absolute
// URL, a mailto, or a fragment-only link is not a local claim and is skipped.
func (c *checker) checkLinks(rel, body string) []string {
	var out []string
	for _, m := range linkPattern.FindAllStringSubmatch(body, -1) {
		target := strings.TrimSpace(m[1])
		if target == "" || strings.HasPrefix(target, "#") || hasScheme(target) {
			continue
		}
		target = strings.SplitN(target, "#", 2)[0]
		target = strings.SplitN(target, "?", 2)[0]
		if target == "" {
			continue
		}
		p := filepath.Join(c.root, filepath.Dir(rel), filepath.FromSlash(target))
		if _, err := os.Stat(p); err == nil {
			continue
		}
		if isGenerated(filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(rel), target)))) {
			continue
		}
		out = append(out, fmt.Sprintf("%s links to %s, which does not exist", rel, target))
	}
	return out
}

// checkPaths reports a backticked repository path that does not exist, and a
// package-qualified citation whose symbol the package no longer declares.
func (c *checker) checkPaths(rel, body string) []string {
	var out []string
	for _, m := range pathPattern.FindAllStringSubmatch(body, -1) {
		cited := strings.TrimSuffix(m[1], "/")
		if c.resolves(cited) {
			continue
		}
		out = append(out, fmt.Sprintf("%s cites `%s`, which does not exist", rel, cited))
	}
	return out
}

// chinese matches a CJK ideograph or a CJK/fullwidth punctuation mark. The
// documents are English: a Chinese UI label belongs in the catalogs, and a
// document that needs to name one quotes the English value or the catalog key.
// README.md is exempt because it carries the product's Chinese name and the
// language switcher.
var chinese = regexp.MustCompile(`[\p{Han}\x{3000}-\x{303F}\x{FF00}-\x{FFEF}]`)

// checkEnglish reports a line that carries Chinese text.
func checkEnglish(rel, body string) []string {
	if rel == "README.md" {
		return nil
	}
	var out []string
	for i, line := range strings.Split(body, "\n") {
		if chinese.MatchString(line) {
			out = append(out, fmt.Sprintf("%s:%d has Chinese text; quote the English label or the catalog key", rel, i+1))
		}
	}
	return out
}

// checkFileNames reports a backticked Go filename that no file in the tree
// carries. A suffix family (`_other.go`) is a pattern, not a claim, and is
// skipped.
func checkFileNames(rel, body string, names map[string]bool) []string {
	var out []string
	for _, m := range filenamePattern.FindAllStringSubmatch(body, -1) {
		name := m[1]
		if strings.HasPrefix(name, "_") || strings.Contains(name, "*") {
			continue
		}
		if !names[name] {
			out = append(out, fmt.Sprintf("%s cites `%s`, and no file has that name", rel, name))
		}
	}
	return out
}

// goFileNames indexes every Go filename in the tree, so a bare citation is
// answered without walking the tree per document.
func goFileNames(root string) (map[string]bool, error) {
	names := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".audit", "node_modules", "bin", "build":
				if path != root {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".go") {
			names[d.Name()] = true
		}
		return nil
	})
	return names, err
}

// resolves reports whether a cited path names something in the tree: a file or
// directory, a package plus a symbol the package declares, or a build output
// the documents are allowed to cite.
func (c *checker) resolves(cited string) bool {
	if _, err := os.Stat(filepath.Join(c.root, filepath.FromSlash(cited))); err == nil {
		return true
	}
	if isGenerated(cited) {
		return true
	}
	dir, symbol := splitSymbol(cited)
	if symbol == "" {
		return false
	}
	return c.declares(dir, symbol)
}

// isGenerated reports whether a cited path is a declared build output.
func isGenerated(cited string) bool {
	for _, prefix := range generatedPaths {
		prefix = strings.TrimSuffix(prefix, "/")
		if cited == prefix || strings.HasPrefix(cited, prefix+"/") {
			return true
		}
	}
	return false
}

// splitSymbol splits a package-qualified citation at the first dot of its last
// segment, so `internal/airplay/alac.EncodeUncompressed` yields the directory
// and the symbol. A path without a dot has no symbol.
func splitSymbol(cited string) (string, string) {
	i := strings.LastIndex(cited, "/")
	dir, last := cited[:i+1], cited[i+1:]
	dot := strings.Index(last, ".")
	if dot <= 0 || dot == len(last)-1 {
		return "", ""
	}
	return dir + last[:dot], last[dot+1:]
}

// declares reports whether the Go package in dir declares symbol. A package
// that cannot be parsed is treated as not declaring it, so a stale citation is
// reported rather than assumed.
func (c *checker) declares(dir, symbol string) bool {
	decls, ok := c.symbols[dir]
	if !ok {
		decls = packageDecls(filepath.Join(c.root, filepath.FromSlash(dir)))
		c.symbols[dir] = decls
	}
	return decls[symbol]
}

// packageDecls collects the names a package declares at file scope: types,
// functions, constants, and variables. A method is not collected; a citation
// names the type it belongs to.
func packageDecls(dir string) map[string]bool {
	decls := map[string]bool{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return decls
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					decls[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					switch s := spec.(type) {
					case *ast.TypeSpec:
						decls[s.Name.Name] = true
					case *ast.ValueSpec:
						for _, n := range s.Names {
							decls[n.Name] = true
						}
					}
				}
			}
		}
	}
	return decls
}

// isIgnored is gone: a git ignore rule cannot be consulted for a path that
// does not exist, and the directory-only form matched unrelated names.

// hasScheme reports whether a link target points outside the repository.
func hasScheme(target string) bool {
	if strings.HasPrefix(target, "//") {
		return true
	}
	i := strings.Index(target, ":")
	if i <= 0 {
		return false
	}
	for _, r := range target[:i] {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && r != '+' && r != '-' && r != '.' {
			return false
		}
	}
	return true
}
