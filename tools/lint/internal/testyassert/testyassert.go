// Package testyassert nudges Glint tests toward testy assertions.
package testyassert

import (
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/analysis"
)

var Analyzer = &analysis.Analyzer{
	Name: "testyassert",
	Doc:  "prefer testy to handwritten conditional failures",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	for _, file := range pass.Files {
		if !strings.HasSuffix(pass.Fset.PositionFor(file.Pos(), false).Filename, "_test.go") {
			continue
		}
		for n := range ast.Preorder(file) {
			stmt, ok := n.(*ast.IfStmt)
			if !ok || stmt.Init != nil || stmt.Else != nil || len(stmt.Body.List) != 1 {
				continue
			}
			// Leave bare predicate calls (e.g. timeout guards) alone.
			switch ast.Unparen(stmt.Cond).(type) {
			case *ast.BinaryExpr, *ast.UnaryExpr, *ast.Ident:
			default:
				continue
			}
			expr, ok := stmt.Body.List[0].(*ast.ExprStmt)
			if !ok {
				continue
			}
			call, ok := expr.X.(*ast.CallExpr)
			if !ok {
				continue
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || types.TypeString(pass.TypesInfo.TypeOf(sel.X), nil) != "*testing.T" {
				continue
			}
			switch sel.Sel.Name {
			case "Error", "Errorf":
				pass.Reportf(sel.Pos(), "use testy/check instead of a conditional %s", sel.Sel.Name)
			case "Fatal", "Fatalf":
				pass.Reportf(sel.Pos(), "use testy/assert instead of a conditional %s", sel.Sel.Name)
			}
		}
	}
	return nil, nil
}
