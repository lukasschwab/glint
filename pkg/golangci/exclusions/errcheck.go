package exclusions

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"

	"github.com/lukasschwab/glint/pkg/diagnostics"
	"golang.org/x/tools/go/analysis"
)

// StdErrorHandling applies the std-error-handling preset to errcheck.
// Native errcheck reports only "unchecked error", so matching the call
// requires source and type information and may differ from formatted output.
func StdErrorHandling(checks []*analysis.Analyzer) {
	for _, a := range checks {
		if a.Name == "errcheck" {
			diagnostics.Filter(a, keepError)
		}
	}
}

const routine = `((os\.)?std(out|err)\..*|.*Close|.*Flush|os\.Remove(All)?|.*print(f|ln)?|os\.(Un)?Setenv)`

var (
	routineError = regexp.MustCompile(`(?i)Error return value of .` + routine + `. is not checked`)
	routineName  = regexp.MustCompile(`(?i)^` + routine + `$`)
)

func keepError(pass *analysis.Pass, d analysis.Diagnostic) bool {
	if d.Message != "unchecked error" {
		return !routineError.MatchString(d.Message)
	}
	call := uncheckedCall(pass.Files, d.Pos)
	return !routineErrorCall(pass, call)
}

// uncheckedCall maps native errcheck's primary position to the offending call.
// It points at the call's opening paren for a discarded expression, or the
// blank identifier for an ignored assignment; range-over-function diagnostics
// may instead point at the range statement. Do not infer a call from a line
// number: the same line may have unrelated statements or expressions.
func uncheckedCall(files []*ast.File, pos token.Pos) *ast.CallExpr {
	if !pos.IsValid() {
		return nil
	}
	var call *ast.CallExpr
	for _, file := range files {
		if pos < file.Pos() || pos >= file.End() {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if n == nil || call != nil || pos < n.Pos() || pos >= n.End() {
				return false
			}
			switch n := n.(type) {
			case *ast.CallExpr:
				if n.Lparen == pos {
					call = n
				}
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if isBlankAt(lhs, pos) {
						call = assignmentCall(n.Rhs, i)
					}
				}
			case *ast.ValueSpec:
				for i, name := range n.Names {
					if isBlankAt(name, pos) {
						call = assignmentCall(n.Values, i)
					}
				}
			case *ast.RangeStmt:
				if n.Pos() == pos || isBlankAt(n.Key, pos) || isBlankAt(n.Value, pos) {
					call, _ = ast.Unparen(n.X).(*ast.CallExpr)
				}
			}
			return call == nil
		})
		break
	}
	return call
}

func isBlankAt(expr ast.Expr, pos token.Pos) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "_" && id.Pos() == pos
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
