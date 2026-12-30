// A test's scratch directory in the temp directory has one maker, internal/testtmp.
//
// A directory os.MkdirTemp makes there is removed by its test's own cleanup,
// which a timeout, a ctrl-C or a SIGKILL skips, so the run leaves it for good (a
// built wake binary is 30 MB). testtmp.New names a directory for its process and
// testtmp.Reap, which a package's TestMain calls, removes the ones whose process
// is gone. So no test file asks os.MkdirTemp for the temp directory itself, none
// os.Mkdirs a path built from os.TempDir() (what internal/daemon's tempRoot did
// until BUG-120), and a package that makes one with testtmp.New reaps in its
// TestMain.
//
// Not covered, on purpose: a directory made at a path that is spelled out
// (os.MkdirTemp("/tmp", ...), a project root; "/tmp" is the temp directory on a
// Linux with no TMPDIR). This is a tripwire for the obvious spellings,
// os.MkdirTemp("", ...), os.MkdirTemp(os.TempDir(), ...) and os.Mkdir or
// os.MkdirAll of a path built from os.TempDir() in the same function, and for a
// Reap that is not in TestMain's own body; an alias (an os.MkdirTemp whose
// directory is a variable), a range variable, a struct field, a package-level
// variable or closure, os.OpenRoot(os.TempDir()), os.Getenv("TMPDIR") or another
// function making the directory is not seen, and nor is where in TestMain the Reap
// sits (one in a case that exits first passes). A name filled from the temp
// directory anywhere in a function counts throughout it, wherever else it is used
// (a selector's field name too), so a name reused for something else is flagged,
// as is a test that points TMPDIR at its own directory before it Mkdirs under it.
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

// fromTempDir is whether the expression is built from the temp directory: it
// calls os.TempDir, or names a variable the function filled from one.
func fromTempDir(e ast.Expr, tainted map[string]bool) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			found = found || tainted[n.Name]
		case ast.Expr:
			found = found || isCallTo(n, "os", "TempDir")
		}
		return !found
	})
	return found
}

// tempDirVars is the names in the body that are assigned something built from
// the temp directory, to a fixed point (root := os.TempDir(), then dir :=
// filepath.Join(root, ...)). A name is taken whatever its scope: a tripwire,
// and a name reused for something else in one function is not worth a scope walk.
func tempDirVars(body ast.Node) map[string]bool {
	tainted := map[string]bool{}
	take := func(names []*ast.Ident, values []ast.Expr) bool {
		from := false
		for _, v := range values {
			from = from || fromTempDir(v, tainted)
		}
		grew := false
		for _, id := range names {
			if from && id.Name != "_" && !tainted[id.Name] {
				tainted[id.Name], grew = true, true
			}
		}
		return grew
	}
	for grew := true; grew; {
		grew = false
		ast.Inspect(body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				var names []*ast.Ident
				for _, lhs := range n.Lhs {
					if id, ok := lhs.(*ast.Ident); ok {
						names = append(names, id)
					}
				}
				grew = take(names, n.Rhs) || grew
			case *ast.ValueSpec:
				grew = take(n.Names, n.Values) || grew
			}
			return true
		})
	}
	return tainted
}

// handMadeTempDirs is every os.Mkdir and os.MkdirAll in the file's functions
// whose path is built from the temp directory: the shape tempRoot had,
// dir := filepath.Join(os.TempDir(), name); os.Mkdir(dir, 0o700).
func handMadeTempDirs(f *ast.File) []*ast.CallExpr {
	var found []*ast.CallExpr
	for _, decl := range f.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		tainted := tempDirVars(fd.Body)
		for _, fn := range []string{"Mkdir", "MkdirAll"} {
			for _, call := range callsTo(fd.Body, "os", fn) {
				if len(call.Args) > 0 && fromTempDir(call.Args[0], tainted) {
					found = append(found, call)
				}
			}
		}
	}
	return found
}

func TestTheHandMadeDirectoryRuleSeesWhatTempRootDid(t *testing.T) {
	for name, tc := range map[string]struct {
		src  string
		want int
	}{
		"the old tempRoot":    {`func f() { dir := filepath.Join(os.TempDir(), name); os.Mkdir(dir, 0o700) }`, 1},
		"in the call":         {`func f() { os.MkdirAll(filepath.Join(os.TempDir(), "x"), 0o700) }`, 1},
		"by two names":        {`func f() { root := os.TempDir(); dir := filepath.Join(root, "x"); os.Mkdir(dir, 0o700) }`, 1},
		"assigned in reverse": {`func f() { var root, dir string; dir = filepath.Join(root, "x"); root = os.TempDir(); os.Mkdir(dir, 0o700) }`, 1},
		"var declaration":     {`func f() { var dir = os.TempDir(); os.Mkdir(dir, 0o700) }`, 1},
		"in a closure":        {`func f() { dir := os.TempDir(); g := func() { os.Mkdir(dir, 0o700) }; g() }`, 1},
		"under t.TempDir":     {`func f(t *testing.T) { dir := filepath.Join(t.TempDir(), "x"); os.Mkdir(dir, 0o700) }`, 0},
		"a path only read":    {`func f() string { dir := os.TempDir(); return filepath.Join(dir, "x") }`, 0},
		"a name elsewhere":    {`func f(sub string) { dir := filepath.Join(sub, "x"); os.Mkdir(dir, 0o700) }; func g() { dir := os.TempDir(); _ = dir }`, 0},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "x.go", "package p\n"+tc.src, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := len(handMadeTempDirs(f)); got != tc.want {
			t.Errorf("%s: %d hand-made directories seen, want %d", name, got, tc.want)
		}
	}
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
		for _, call := range handMadeTempDirs(f) {
			t.Errorf("%s: a directory os.Mkdir makes under the temp directory is left behind when the run is killed; "+
				"make it with testtmp.New", fset.Position(call.Pos()))
		}
		dir := path.Dir(filepath.ToSlash(rel))
		makes[dir] = makes[dir] || len(callsTo(f, "testtmp", "New")) > 0
		reaps[dir] = reaps[dir] || len(testMainCalls(f, "testtmp", "Reap")) > 0
	}
	// The packages whose TestMain reaps, named so that a walk which missed
	// them, or a TestMain that lost the call, cannot pass by finding nothing.
	for _, dir := range []string{"cmd/wake", "internal/daemon", "internal/mcp"} {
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
