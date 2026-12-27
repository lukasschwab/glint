package nolint_test

import (
	"embed"
	"go/ast"
	"io/fs"
	"testing"

	"github.com/lukasschwab/glint/internal/testfixture"
	"github.com/lukasschwab/glint/pkg/nolint"
	nilinterface "github.com/lukasschwab/nilinterface/pkg/analyzer"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"

	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

//go:embed testdata
var fixtures embed.FS

//go:embed testdata/a.go testdata/common.go testdata/i.go
var fileScopeFixtures embed.FS

func TestFileScopeInMemory(t *testing.T) {
	files, err := fs.Sub(fileScopeFixtures, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	a := *nilinterface.Analyzer
	nolint.Wrap(&a)
	roots := testfixture.Analyze(t, files, &a)
	got := roots[0].Diagnostics
	if len(got) != 1 || roots[0].Package.Fset.Position(got[0].Pos).Filename != "a.go" {
		t.Fatalf("expected a single finding in a.go, got %v", got)
	}
}

func TestAnalyzer(t *testing.T) {
	testdata := testfixture.Dir(t, fixtures)
	a := *nilinterface.Analyzer
	nolint.Wrap(&a)
	analysistest.Run(t, testdata, &a, "./...")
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
