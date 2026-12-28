package golangci

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"sync"

	"github.com/lukasschwab/glint/pkg/diagnostics"
	"golang.org/x/tools/go/analysis"
)

const routine = `((os\.)?std(out|err)\..*|.*Close|.*Flush|os\.Remove(All)?|.*print(f|ln)?|os\.(Un)?Setenv)`

var (
	routineError = regexp.MustCompile(`(?i)Error return value of .` + routine + `. is not checked`)
	routineName  = regexp.MustCompile(`(?i)^` + routine + `$`)
)

func filterErrcheck(a *analysis.Analyzer) {
	run := a.Run
	a.Run = func(pass *analysis.Pass) (any, error) {
		// Keep the index local to this package, and skip it entirely on clean runs.
		calls := sync.OnceValue(func() map[token.Pos]*ast.CallExpr { return indexCalls(pass.Files) })
		local := analysis.Analyzer{Run: run}
		diagnostics.Filter(&local, func(p *analysis.Pass, d analysis.Diagnostic) bool {
			if d.Message != "unchecked error" {
				return !routineError.MatchString(d.Message)
			}
			return !routineErrorCall(p, calls()[d.Pos])
		})
		return local.Run(pass)
	}
}

// Native errcheck reports a discarded call at its opening paren, an ignored
// assignment at the blank identifier, and a range at the loop or its blanks.
func indexCalls(files []*ast.File) map[token.Pos]*ast.CallExpr {
	calls := make(map[token.Pos]*ast.CallExpr)
	recordBlank := func(expr ast.Expr, call *ast.CallExpr) {
		if id, ok := expr.(*ast.Ident); ok && id.Name == "_" && call != nil {
			calls[id.Pos()] = call
		}
	}
	for _, file := range files {
		for node := range ast.Preorder(file) {
			switch n := node.(type) {
			case *ast.CallExpr:
				if n.Lparen.IsValid() {
					calls[n.Lparen] = n
				}
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					recordBlank(lhs, assignmentCall(n.Rhs, i))
				}
			case *ast.ValueSpec:
				for i, name := range n.Names {
					recordBlank(name, assignmentCall(n.Values, i))
				}
			case *ast.RangeStmt:
				if call, ok := ast.Unparen(n.X).(*ast.CallExpr); ok {
					calls[n.Pos()] = call
					recordBlank(n.Key, call)
					recordBlank(n.Value, call)
				}
			}
		}
	}
	return calls
}

func assignmentCall(rhs []ast.Expr, index int) *ast.CallExpr {
	if len(rhs) == 1 {
		index = 0 // a sole call may supply a tuple
	}
	if index >= len(rhs) {
		return nil
	}
	call, _ := rhs[index].(*ast.CallExpr)
	return call
}

func routineErrorCall(pass *analysis.Pass, call *ast.CallExpr) bool {
	if call == nil || pass.TypesInfo == nil {
		return false
	}
	fun := ast.Unparen(call.Fun)
	// Generic package functions may have explicit type arguments.
	switch expr := fun.(type) {
	case *ast.IndexExpr:
		fun = expr.X
	case *ast.IndexListExpr:
		fun = expr.X
	}
	selector, ok := ast.Unparen(fun).(*ast.SelectorExpr)
	if !ok {
		// Golangci's errcheck messages do not include unqualified function
		// calls, so a local function named Close isn't excluded.
		return false
	}
	fn, ok := pass.TypesInfo.ObjectOf(selector.Sel).(*types.Func)
	if !ok {
		return false
	}
	if name := dottedSelector(selector); name != "" {
		return routineName.MatchString(name)
	}
	// Complex receivers have no simple dotted name; use their resolved method
	// name, as the rendered errcheck issue does.
	return routineName.MatchString(fn.FullName())
}

func dottedSelector(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.SelectorExpr:
		if receiver := dottedSelector(expr.X); receiver != "" {
			return receiver + "." + expr.Sel.Name
		}
	}
	return ""
}
