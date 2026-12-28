// Package embeddedtestdata checks that analysistest fixtures are test inputs.
package embeddedtestdata

import (
	"go/ast"
	"go/constant"
	"go/types"
	"path/filepath"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
	"golang.org/x/tools/go/types/typeutil"
)

var Analyzer = &analysis.Analyzer{
	Name:     "embeddedtestdata",
	Doc:      "reports analysistest calls that read fixtures directly from the checkout",
	Requires: []*analysis.Analyzer{inspect.Analyzer},
	Run:      run,
}

const analysistestPath = "golang.org/x/tools/go/analysis/analysistest"

func run(pass *analysis.Pass) (any, error) {
	inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
	for node := range inspect.PreorderSeq((*ast.CallExpr)(nil)) {
		call := node.(*ast.CallExpr)
		fn := typeutil.StaticCallee(pass.TypesInfo, call)
		if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != analysistestPath || fn.Signature().Recv() != nil {
			continue
		}
		switch fn.Name() {
		case "TestData":
			pass.Reportf(call.Pos(), "replace analysistest.TestData with embedded fixtures staged via analysistest.WriteFiles")
		case "Run", "RunWithSuggestedFixes":
			if len(call.Args) >= 2 && relativeDir(pass.TypesInfo, call.Args[1]) {
				pass.Reportf(call.Args[1].Pos(), "embed relative fixture directories and stage them via analysistest.WriteFiles so fixture changes invalidate the test cache")
			}
		}
	}
	return nil, nil
}

// Only recognize constant paths and joins of constants. A variable or helper
// may point to a temporary directory populated from embedded files.
func relativeDir(info *types.Info, dir ast.Expr) bool {
	parts := []ast.Expr{dir}
	if call, ok := ast.Unparen(dir).(*ast.CallExpr); ok {
		fn := typeutil.StaticCallee(info, call)
		if fn == nil || fn.FullName() != "path/filepath.Join" {
			return false
		}
		parts = call.Args
	}
	var names []string
	for _, part := range parts {
		value := info.Types[part].Value
		if value == nil || value.Kind() != constant.String {
			return false
		}
		names = append(names, constant.StringVal(value))
	}
	path := filepath.Join(names...)
	return path != "" && !filepath.IsAbs(path)
}
