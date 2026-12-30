// A test's scratch directory in the temp directory has one maker, internal/testtmp.
//
// A directory os.MkdirTemp makes there is removed by its test's own cleanup,
// which a timeout, a ctrl-C or a SIGKILL skips, so the run leaves it for good (a
// built wake binary is 30 MB). testtmp.New names a directory for its process and
// testtmp.Reap, which a package's TestMain calls, removes the ones whose process
// is gone. So no test file asks os.MkdirTemp for the temp directory itself, and
// a package that makes one with testtmp.New reaps in its TestMain.
//
// Not covered, on purpose: a directory made at a path that is spelled out
// (os.MkdirTemp("/tmp", ...), a project root; "/tmp" is the temp directory on a
// Linux with no TMPDIR), and internal/daemon's tempRoot, which os.Mkdirs a
// fixed-width name under os.TempDir() to hold its socket-path budget
// (docs/notes/bugs.md, BUG-115). This is a tripwire for the obvious spellings,
// os.MkdirTemp("", ...) and os.MkdirTemp(os.TempDir(), ...), and for a Reap that
// is not in TestMain's own body; an alias, a variable, os.Getenv("TMPDIR") or
// another function making the directory is not seen.
package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"testing"
)

// isCallTo is whether the expression is a call of pkg.fn.
func isCallTo(e ast.Expr, pkg, fn string) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != fn {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}

// callsTo is every call of pkg.fn under the node.
func callsTo(root ast.Node, pkg, fn string) []*ast.CallExpr {
	var found []*ast.CallExpr
	ast.Inspect(root, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && isCallTo(e, pkg, fn) {
			found = append(found, e.(*ast.CallExpr))
		}
		return true
	})
	return found
}

// testMainCalls is every call of pkg.fn in the file's TestMain itself.
func testMainCalls(f *ast.File, pkg, fn string) []*ast.CallExpr {
	for _, decl := range f.Decls {
		if fd, ok := decl.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "TestMain" && fd.Body != nil {
			return callsTo(fd.Body, pkg, fn)
		}
	}
	return nil
}

// asksForTheTempDir is whether a MkdirTemp call leaves its directory to the
// temp directory: "" or os.TempDir().
func asksForTheTempDir(call *ast.CallExpr) bool {
	if len(call.Args) == 0 {
		return false
	}
	if lit, ok := call.Args[0].(*ast.BasicLit); ok {
		return lit.Kind == token.STRING && lit.Value == `""`
	}
	return isCallTo(call.Args[0], "os", "TempDir")
}

func TestNoTestMakesItsTempDirectoryOutsideTesttmp(t *testing.T) {
	fset := token.NewFileSet()
	makes, reaps := map[string]bool{}, map[string]bool{}
	for _, rel := range testGoFiles(t) {
		f, err := parser.ParseFile(fset, filepath.Join(repoRoot, rel), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, call := range callsTo(f, "os", "MkdirTemp") {
			if asksForTheTempDir(call) {
				t.Errorf("%s: os.MkdirTemp in the temp directory is left behind when the run is killed; "+
					"make it with testtmp.New", fset.Position(call.Pos()))
			}
		}
		dir := path.Dir(filepath.ToSlash(rel))
		makes[dir] = makes[dir] || len(callsTo(f, "testtmp", "New")) > 0
		reaps[dir] = reaps[dir] || len(testMainCalls(f, "testtmp", "Reap")) > 0
	}
	// The two packages whose TestMain reaps, named so that a walk which missed
	// them, or a TestMain that lost the call, cannot pass by finding nothing.
	for _, dir := range []string{"cmd/wake", "internal/mcp"} {
		if !reaps[dir] {
			t.Errorf("%s: no TestMain calls testtmp.Reap, so a killed run's directories stay for good", dir)
		}
	}
	for dir, made := range makes {
		if made && !reaps[dir] {
			t.Errorf("%s makes scratch directories with testtmp.New and its TestMain never calls testtmp.Reap", dir)
		}
	}
}
