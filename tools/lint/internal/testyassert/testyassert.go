// Package testyassert checks Glint's handwritten and testy assertions.
package testyassert

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var Analyzer = &analysis.Analyzer{
	Name: "testyassert",
	Doc:  "prefer specific testy assertions in Glint tests",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if !strings.HasSuffix(pass.Fset.File(file.Pos()).Name(), "_test.go") {
			continue
		}
		ast.PreorderStack(file, nil, func(node ast.Node, stack []ast.Node) bool {
			switch n := node.(type) {
			case *ast.IfStmt:
				// Replacing the tail of an else-if chain with a call isn't valid Go.
				_, chained := stack[len(stack)-1].(*ast.IfStmt)
				if !chained && n.Init == nil && n.Else == nil && len(n.Body.List) == 1 {
					checkIf(pass, file, n)
				}
			case *ast.CallExpr:
				checkCall(pass, file, n)
			}
			return true
		})
	}
	return nil, nil
}

const testy = "github.com/peterldowns/testy/"

func checkCall(pass *analysis.Pass, file *ast.File, call *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return
	}
	pkg, ok := pass.TypesInfo.Uses[id].(*types.PkgName)
	if !ok || (pkg.Imported().Path() != testy+"assert" && pkg.Imported().Path() != testy+"check") {
		return
	}
	switch sel.Sel.Name {
	case "Equal", "NotEqual":
		if len(call.Args) != 3 {
			return
		}
		if got, want, ok := reversed(pass.TypesInfo, call.Args[1], call.Args[2]); ok {
			pass.Report(analysis.Diagnostic{
				Pos: sel.Pos(), End: sel.End(),
				Message: "pass the expected value before the actual value to " + id.Name + "." + sel.Sel.Name,
				SuggestedFixes: []analysis.SuggestedFix{{
					Message: "Swap expected and actual values",
					TextEdits: []analysis.TextEdit{
						replace(call.Args[1], want),
						replace(call.Args[2], got),
					},
				}},
			})
		}
		return
	case "True", "False":
		if len(call.Args) != 2 {
			return
		}
	default:
		return
	}
	cmp, ok := ast.Unparen(call.Args[1]).(*ast.BinaryExpr)
	if !ok {
		return
	}
	method, errID := comparison(pass.TypesInfo, cmp, sel.Sel.Name == "True")
	if method == "" {
		return
	}
	d := analysis.Diagnostic{
		Pos: sel.Sel.Pos(), End: sel.Sel.End(),
		Message: "use " + id.Name + "." + method + " instead of " + id.Name + "." + sel.Sel.Name + " with a comparison",
	}
	var args string
	if errID != nil {
		args = errID.Name
	} else if got, want, ok := reversed(pass.TypesInfo, cmp.X, cmp.Y); ok {
		args = want + ", " + got
	}
	if args != "" && !hasComments(file, cmp) && cmp == call.Args[1] {
		d.SuggestedFixes = []analysis.SuggestedFix{{
			Message:   "Use " + method,
			TextEdits: []analysis.TextEdit{replace(sel.Sel, method), replace(cmp, args)},
		}}
	}
	pass.Report(d)
}

func replace(n ast.Node, s string) analysis.TextEdit {
	return analysis.TextEdit{Pos: n.Pos(), End: n.End(), NewText: []byte(s)}
}

// Only swap bare, side-effect-free scalar operands with clear roles.
func reversed(info *types.Info, x, y ast.Expr) (string, string, bool) {
	got, ok := x.(*ast.Ident)
	if !ok || (got.Name != "got" && got.Name != "actual") {
		return "", "", false
	}
	if _, ok := types.Unalias(info.TypeOf(x)).(*types.Basic); !ok || !types.Identical(info.TypeOf(x), info.TypeOf(y)) {
		return "", "", false
	}
	switch want := y.(type) {
	case *ast.BasicLit:
		return got.Name, want.Value, true
	case *ast.Ident:
		return got.Name, want.Name, want.Name == "want" || want.Name == "expected"
	}
	return "", "", false
}

func checkIf(pass *analysis.Pass, file *ast.File, stmt *ast.IfStmt) {
	expr, ok := stmt.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return
	}
	call, ok := expr.X.(*ast.CallExpr)
	if !ok {
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	recv, ok := sel.X.(*ast.Ident)
	if !ok || !isTestingT(pass.TypesInfo.TypeOf(recv)) {
		return
	}
	var pkg string
	switch sel.Sel.Name {
	case "Fatal", "Fatalf":
		pkg = "assert"
	case "Error", "Errorf":
		pkg = "check"
	default:
		return
	}

	method, errID := assertion(pass.TypesInfo, ast.Unparen(stmt.Cond))
	if method == "" {
		return
	}
	d := analysis.Diagnostic{
		Pos: stmt.Pos(), End: stmt.Cond.End(),
		Message: "use testy/" + pkg + "." + method + " instead of a handwritten assertion",
	}
	// Only rewrite the bare t.Fatal(err) / t.Error(err) idiom. Leave
	// formatting, failure-only computations and extra context to the author.
	if method == "NoError" && errID != nil && len(call.Args) == 1 && !strings.HasSuffix(sel.Sel.Name, "f") {
		if arg, ok := call.Args[0].(*ast.Ident); ok && pass.TypesInfo.Uses[arg] == pass.TypesInfo.Uses[errID] {
			d.SuggestedFixes = noErrorFix(pass, file, stmt, pkg, recv.Name, errID.Name)
		}
	}
	pass.Report(d)
}

func isTestingT(t types.Type) bool {
	ptr, ok := types.Unalias(t).(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := types.Unalias(ptr.Elem()).(*types.Named)
	return ok && n.Obj().Name() == "T" && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "testing"
}

func assertion(info *types.Info, cond ast.Expr) (string, *ast.Ident) {
	if info.Types[cond].Value != nil {
		return "", nil
	}
	switch c := cond.(type) {
	case *ast.Ident:
		if types.Identical(info.TypeOf(c), types.Typ[types.Bool]) {
			return "False", nil
		}
	case *ast.UnaryExpr:
		if id, ok := c.X.(*ast.Ident); ok && c.Op == token.NOT && types.Identical(info.TypeOf(id), types.Typ[types.Bool]) {
			return "True", nil
		}
	case *ast.BinaryExpr:
		return comparison(info, c, false)
	}
	return "", nil
}

// A handwritten if describes failure, just like testy.False.
func comparison(info *types.Info, c *ast.BinaryExpr, wantTrue bool) (string, *ast.Ident) {
	if (c.Op != token.EQL && c.Op != token.NEQ) || info.Types[c].Value != nil {
		return "", nil
	}
	equal := (c.Op == token.EQL) == wantTrue
	left := info.TypeOf(c.X)
	// Passing a nil concrete error pointer as an error changes its nilness.
	if id, ok := c.X.(*ast.Ident); ok && info.Types[c.Y].IsNil() && types.Identical(left, types.Universe.Lookup("error").Type()) {
		if equal {
			return "NoError", id
		}
		return "Error", id
	}
	// testy.Equal uses go-cmp, not ==. Don't suggest it for pointers,
	// interfaces, structs or named types with custom equality methods.
	if _, ok := types.Unalias(left).(*types.Basic); ok && types.Identical(left, info.TypeOf(c.Y)) {
		if equal {
			return "Equal", nil
		}
		return "NotEqual", nil
	}
	return "", nil
}

func hasComments(file *ast.File, n ast.Node) bool {
	for _, group := range file.Comments {
		if group.Pos() >= n.Pos() && group.Pos() < n.End() {
			return true
		}
	}
	return false
}

func noErrorFix(pass *analysis.Pass, file *ast.File, stmt *ast.IfStmt, pkg, recv, arg string) []analysis.SuggestedFix {
	if hasComments(file, stmt) {
		return nil
	}
	for _, spec := range file.Imports {
		name := pass.TypesInfo.PkgNameOf(spec)
		if name == nil || name.Imported().Path() != testy+pkg {
			continue
		}
		scope := pass.Pkg.Scope().Innermost(stmt.Pos())
		if _, obj := scope.LookupParent(name.Name(), stmt.Pos()); obj != name {
			continue
		}
		replacement := name.Name() + ".NoError(" + recv + ", " + arg + ")"
		return []analysis.SuggestedFix{{
			Message:   "Replace with " + replacement,
			TextEdits: []analysis.TextEdit{replace(stmt, replacement)},
		}}
	}
	return nil
}
