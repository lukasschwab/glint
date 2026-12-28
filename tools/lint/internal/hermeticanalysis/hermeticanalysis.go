// Package hermeticanalysis guards Glint's own analyzers against inputs
// that go vet can't account for when reusing cached analysis results.
package hermeticanalysis

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

var Analyzer = &analysis.Analyzer{
	Name:     "hermeticanalysis",
	Doc:      "check for direct untracked inputs in analyzer Run implementations",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

func run(pass *analysis.Pass) (any, error) {
	tree := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	// Find actual Run bindings, not every function that takes a *Pass.
	// Don't follow function variables, factories or calls into helpers.
	named := make(map[*types.Func]bool)
	bind := func(field, value ast.Expr) {
		id := identifier(field)
		if id == nil || id.Name != "Run" || !isRun(pass.TypesInfo.ObjectOf(id)) {
			return
		}
		if lit, ok := ast.Unparen(value).(*ast.FuncLit); ok {
			check(pass, lit.Body)
		} else if id := identifier(value); id != nil {
			if fn, ok := pass.TypesInfo.ObjectOf(id).(*types.Func); ok {
				named[fn.Origin()] = true
			}
		}
	}
	for node := range tree.PreorderSeq((*ast.KeyValueExpr)(nil), (*ast.AssignStmt)(nil)) {
		switch n := node.(type) {
		case *ast.KeyValueExpr:
			bind(n.Key, n.Value)
		case *ast.AssignStmt:
			if len(n.Lhs) == len(n.Rhs) {
				for i, lhs := range n.Lhs {
					bind(lhs, n.Rhs[i])
				}
			}
		}
	}

	for node := range tree.PreorderSeq((*ast.FuncDecl)(nil)) {
		decl := node.(*ast.FuncDecl)
		fn, _ := pass.TypesInfo.Defs[decl.Name].(*types.Func)
		if named[fn] && decl.Body != nil {
			check(pass, decl.Body)
		}
	}
	return nil, nil
}

func isRun(obj types.Object) bool {
	field, ok := obj.(*types.Var)
	if !ok || !field.IsField() {
		return false
	}
	pkg := field.Pkg()
	if pkg == nil || (pkg.Path() != "golang.org/x/tools/go/analysis" && pkg.Path() != "go/analysis") {
		return false
	}
	analyzer := pkg.Scope().Lookup("Analyzer")
	if analyzer == nil {
		return false
	}
	run, _, _ := types.LookupFieldOrMethod(analyzer.Type(), false, pkg, "Run")
	return field == run
}

func identifier(expr ast.Expr) *ast.Ident {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return e
	case *ast.SelectorExpr:
		return e.Sel
	}
	return nil
}

func check(pass *analysis.Pass, body *ast.BlockStmt) {
	ast.Inspect(body, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.FuncLit:
			// Nested functions may run elsewhere, or be Runs in their own right.
			return false
		case *ast.CallExpr:
			fn := typeutil.StaticCallee(pass.TypesInfo, n)
			if fn == nil {
				return true
			}
			switch name := fn.FullName(); name {
			case "os.ReadFile", "os.Open":
				pass.Reportf(n.Pos(), "%s bypasses the analysis driver; use pass.ReadFile for declared inputs", name)
			// The repository-wide forbidigo rule covers os.Getenv and os.LookupEnv.
			case "os.Environ", "os.ReadDir", "path/filepath.Glob", "path/filepath.Walk", "path/filepath.WalkDir":
				pass.Reportf(n.Pos(), "%s reads inputs outside the analysis cache key", name)
			}
		}
		return true
	})
}
