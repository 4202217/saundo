// Command check-arch turns the architecture rules in AGENTS.md into a gate.
// It parses the tree once and reports every violated import seam and the
// concurrency shapes it can see: a go statement, time.AfterFunc, or time.Sleep
// in a listed sans-I/O package, time.After or time.Tick anywhere in product
// code, and a data channel made without a visible capacity, whether its type
// is written out or named anywhere in the same package. A struct{} signal
// channel is allowed, and a channel type imported from another package is
// beyond what a parser-only check can see. It rejects an `import "C"`, because
// the build is pure Go, and a socket, process, or syscall imported by a
// sans-I/O package, because those belong to the host. It also rejects a direct
// dependency that is not on the allowlist, so a stale library cannot enter just
// because it compiles.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/mod/modfile"
)

type importRule struct {
	path  string
	allow []string
	why   string
}

// allowedModules are the modules product code may require directly. A new
// dependency must be added here on purpose, so a stale library cannot enter
// just because it compiles; go-wca and grandcat/zeroconf are absent by
// construction.
var allowedModules = map[string]bool{
	"github.com/ebitengine/purego": true,
	"github.com/egoist/mygo":       true,
	"github.com/hashicorp/mdns":    true,
	"github.com/miekg/dns":         true,
	"golang.org/x/crypto":          true,
	"golang.org/x/mod":             true,
	"golang.org/x/sys":             true,
}

var importRules = []importRule{
	{
		path:  "github.com/egoist/mygo",
		allow: []string{"internal/app/", "cmd/saundo/"},
		why:   "the native UI toolkit belongs to the UI layer",
	},
	{
		path:  "saundo/internal/app",
		allow: []string{"cmd/saundo/"},
		why:   "the app package is a leaf",
	},
	{
		path:  "saundo/internal/engine",
		allow: []string{"internal/app/", "cmd/saundo/"},
		why:   "the engine is UI-agnostic and lower layers do not import it",
	},
}

// sansIOPackages own no sockets, timers, or threads. The host pushes events
// into them; a goroutine here would escape the single-owner event loop.
var sansIOPackages = []string{
	"internal/airplay/sender/",
	"internal/airplay/crypto/",
	"internal/airplay/alac/",
	"internal/airplay/device/",
	"internal/audio/",
}

// hostImports name the packages that reach the OS. A sans-I/O package takes
// bytes in and returns bytes out, so a socket, a process, or a syscall there
// belongs to the host instead.
var hostImports = map[string]string{
	"net":     "sockets belong to the host, which pushes connection events in",
	"syscall": "the OS boundary belongs to the host",
	"os/exec": "a child process belongs to the host, never the sans-I/O core",
}

// timerCalls name the standard-library helpers that leave a timer or ticker
// running until it fires, with no handle to stop it early.
var timerCalls = map[string]string{
	"After": "time.After cannot be stopped; use time.NewTimer and Stop it",
	"Tick":  "time.Tick leaks its ticker; use time.NewTicker and Stop it",
}

// sansIOCalls name the standard-library helpers a sans-I/O package may not
// call: they start a goroutine or block the host's loop, and such a package
// owns neither.
var sansIOCalls = map[string]string{
	"AfterFunc": "it starts a goroutine",
	"Sleep":     "it blocks the host's event loop",
}

func main() {
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "check-arch:", err)
		os.Exit(2)
	}
	if err := run(root); err != nil {
		fmt.Fprintln(os.Stderr, "check-arch:", err)
		os.Exit(1)
	}
}

// productFile is one parsed file the concurrency rules apply to.
type productFile struct {
	rel  string
	file *ast.File
}

// run checks every Go file under root and returns the violations together, so
// one pass reports the whole seam break instead of the first line. Channel
// type declarations are collected per package before the files are checked, so
// a make in one file sees a type named in another.
func run(root string) error {
	violations, err := checkModules(filepath.Join(root, "go.mod"))
	if err != nil {
		return err
	}
	var product []productFile
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch {
			case strings.HasPrefix(d.Name(), "."), strings.HasPrefix(d.Name(), "_"):
				return filepath.SkipDir
			case d.Name() == "bin", d.Name() == "build", d.Name() == "node_modules", d.Name() == "testdata", d.Name() == "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		f, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		violations = append(violations, checkImports(rel, f)...)
		if isProduct(rel) && !strings.HasSuffix(rel, "_test.go") {
			product = append(product, productFile{rel: rel, file: f})
		}
		return nil
	})
	if err != nil {
		return err
	}
	byDir := map[string][]productFile{}
	for _, pf := range product {
		dir := path.Dir(pf.rel)
		byDir[dir] = append(byDir[dir], pf)
	}
	for _, files := range byDir {
		channelTypes := channelTypeNames(files)
		for _, pf := range files {
			violations = append(violations,
				checkGoroutines(pf.rel, fset, pf.file)...)
			violations = append(violations,
				checkTimers(pf.rel, fset, pf.file)...)
			violations = append(violations,
				checkChannels(pf.rel, fset, pf.file, channelTypes)...)
			violations = append(violations,
				checkAssertions(pf.rel, fset, pf.file)...)
		}
	}
	sort.Strings(violations)
	if len(violations) > 0 {
		return fmt.Errorf("architecture seams broke:\n  %s", strings.Join(violations, "\n  "))
	}
	fmt.Println("check-arch: architecture seams hold")
	return nil
}

// checkModules fails closed on a direct dependency that is not on the
// allowlist. Indirect modules follow their parents and are not judged here.
func checkModules(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("go.mod: %w", err)
	}
	f, err := modfile.Parse(path, data, nil)
	if err != nil {
		return nil, fmt.Errorf("go.mod: %w", err)
	}
	var out []string
	for _, req := range f.Require {
		if req.Indirect || allowedModules[req.Mod.Path] {
			continue
		}
		out = append(out, fmt.Sprintf(
			"go.mod requires %s directly; add it to check-arch's allowlist if it belongs on the critical path",
			req.Mod.Path))
	}
	return out, nil
}

func checkImports(rel string, f *ast.File) []string {
	var out []string
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if p == "C" {
			out = append(out, fmt.Sprintf("%s imports C; the build is pure Go with CGO_ENABLED=0", rel))
			continue
		}
		why, host := hostImports[p]
		if !host && strings.HasPrefix(p, "net/") {
			why, host = hostImports["net"], true
		}
		if host && underAny(rel, sansIOPackages) {
			out = append(out, fmt.Sprintf("%s imports %s, but it is sans-I/O: %s", rel, p, why))
			continue
		}
		for _, rule := range importRules {
			if p != rule.path && !strings.HasPrefix(p, rule.path+"/") {
				continue
			}
			if underAny(rel, rule.allow) {
				continue
			}
			out = append(out, fmt.Sprintf("%s imports %s; %s", rel, p, rule.why))
		}
	}
	return out
}

func underAny(rel string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}

func isProduct(rel string) bool {
	return strings.HasPrefix(rel, "internal/") || strings.HasPrefix(rel, "cmd/")
}

func checkGoroutines(rel string, fset *token.FileSet, f *ast.File) []string {
	if !underAny(rel, sansIOPackages) {
		return nil
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		g, ok := n.(*ast.GoStmt)
		if !ok {
			return true
		}
		out = append(out, fmt.Sprintf(
			"%s starts a goroutine; this package is sans-I/O and owns no threads",
			at(rel, fset, g.Pos())))
		return true
	})
	return out
}

func checkTimers(rel string, fset *token.FileSet, f *ast.File) []string {
	names := timeNames(f)
	if len(names) == 0 {
		return nil
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || !names[id.Name] {
			return true
		}
		if why, banned := sansIOCalls[sel.Sel.Name]; banned && underAny(rel, sansIOPackages) {
			out = append(out, fmt.Sprintf(
				"%s calls %s.%s; %s, and this package is sans-I/O",
				at(rel, fset, call.Pos()), id.Name, sel.Sel.Name, why))
			return true
		}
		why, banned := timerCalls[sel.Sel.Name]
		if !banned {
			return true
		}
		out = append(out, fmt.Sprintf("%s calls %s.%s; %s",
			at(rel, fset, call.Pos()), id.Name, sel.Sel.Name, why))
		return true
	})
	return out
}

func timeNames(f *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil || p != "time" {
			continue
		}
		name := "time"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name != "_" && name != "." {
			names[name] = true
		}
	}
	return names
}

// checkChannels requires an explicit capacity on a data channel made with a
// literal or named channel type. The named set spans the package, so its
// declaration may live in another file; a type imported from another package
// remains a blind spot for a parser-only check. A struct{} channel is a
// signal with no payload, so an unbuffered one is the intended shape.
func checkChannels(rel string, fset *token.FileSet, f *ast.File, aliases map[string]bool) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return true
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok || id.Name != "make" {
			return true
		}
		if ch, ok := call.Args[0].(*ast.ChanType); ok {
			if !emptyStruct(ch.Value) {
				out = append(out, fmt.Sprintf(
					"%s makes a data channel with no capacity; declare one, or use a struct{} signal channel",
					at(rel, fset, call.Pos())))
			}
			return true
		}
		if alias, ok := call.Args[0].(*ast.Ident); ok && aliases[alias.Name] {
			out = append(out, fmt.Sprintf(
				"%s makes a channel through the named channel type %s; write make(chan T, n) so the gate can see the capacity",
				at(rel, fset, call.Pos()), alias.Name))
		}
		return true
	})
	return out
}

// checkAssertions fails a type assertion whose ok is discarded: a failed
// assertion means unknown, not empty, and the empty collapse has bitten the
// decode paths before — a non-string bplist key collapsed to "" and two
// entries overwrote each other silently. The panicking single-value form is
// loud and stays allowed.
func checkAssertions(rel string, fset *token.FileSet, f *ast.File) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || assign.Tok == token.ILLEGAL {
			return true
		}
		// A comma-ok assertion produces two values per right-hand side; the
		// ok is the second left-hand ident of its pair.
		if len(assign.Lhs) != 2*len(assign.Rhs) {
			return true
		}
		for i, rhs := range assign.Rhs {
			assert, ok := rhs.(*ast.TypeAssertExpr)
			if !ok || assert.Type == nil { // nil Type is a type switch
				continue
			}
			okIdent, ok := assign.Lhs[2*i+1].(*ast.Ident)
			if !ok || okIdent.Name != "_" {
				continue
			}
			out = append(out, fmt.Sprintf(
				"%s discards the ok from a type assertion; a failed decode means unknown, not empty — handle ok or return the error",
				at(rel, fset, assert.Pos())))
		}
		return true
	})
	return out
}

// channelTypeNames collects the channel types declared anywhere in one
// package, so a make in one file is checked against a type declared in
// another.
func channelTypeNames(files []productFile) map[string]bool {
	names := map[string]bool{}
	for _, pf := range files {
		for _, decl := range pf.file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if _, ok := ts.Type.(*ast.ChanType); ok {
					names[ts.Name.Name] = true
				}
			}
		}
	}
	return names
}

func emptyStruct(e ast.Expr) bool {
	st, ok := e.(*ast.StructType)
	return ok && (st.Fields == nil || len(st.Fields.List) == 0)
}

func at(rel string, fset *token.FileSet, pos token.Pos) string {
	return fmt.Sprintf("%s:%d", rel, fset.Position(pos).Line)
}
