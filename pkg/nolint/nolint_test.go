package nolint_test

import (
	"embed"
	"go/ast"
	"testing"

	"github.com/lukasschwab/glint/internal/testfixture"
	"github.com/lukasschwab/glint/pkg/nolint"
	nilinterface "github.com/lukasschwab/nilinterface/pkg/analyzer"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/assign"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

//go:embed testdata
var fixtures embed.FS

func TestFileScopeInMemory(t *testing.T) {
	a := *assign.Analyzer
	nolint.Wrap(&a)
	roots := testfixture.Analyze(t, map[string]string{
		"a.go": "//nolint:assign\npackage p\nfunc f(x int) { x = x }",
		"b.go": "package p\nfunc g(x int) { x = x }",
	}, &a)
	got := roots[0].Diagnostics
	if len(got) != 1 || roots[0].Package.Fset.Position(got[0].Pos).Filename != "b.go" {
		t.Fatalf("expected a single finding in b.go, got %v", got)
	}
}

func TestAnalyzer(t *testing.T) {
	testdata := testfixture.Dir(t, fixtures)
	nolint.Wrap(nilinterface.Analyzer)
	analysistest.Run(t, testdata, nilinterface.Analyzer, "./...")
}

func TestAnalyzerUsingInspector(t *testing.T) {
	testdata := testfixture.Dir(t, fixtures)
	analyzer := &analysis.Analyzer{
		Name:     "inspectprobe",
		Doc:      "reports main calls through a required inspector",
		Requires: []*analysis.Analyzer{inspect.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			inspect := pass.ResultOf[inspect.Analyzer].(*inspector.Inspector)
			inspect.Preorder([]ast.Node{(*ast.CallExpr)(nil)}, func(node ast.Node) {
				call := node.(*ast.CallExpr)
				name, ok := call.Fun.(*ast.Ident)
				if ok && name.Name == "main" {
					pass.Reportf(call.Pos(), "nil passed to interface parameter")
				}
			})
			return nil, nil
		},
	}
	nolint.Wrap(analyzer)
	analysistest.Run(t, testdata, analyzer, "./...")
}
