package nolint_test

import (
	"embed"
	"go/ast"
	"io/fs"
	"testing"

	"github.com/lukasschwab/glint/pkg/nolint"
	nilinterface "github.com/lukasschwab/nilinterface/pkg/analyzer"
	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/ast/inspector"
)

//go:embed testdata/*.go
var fixtures embed.FS

func runWrapped(t *testing.T, a *analysis.Analyzer) {
	t.Helper()
	names, err := fs.Glob(fixtures, "testdata/*.go")
	assert.NoError(t, err)
	files := make(map[string]string, len(names))
	for _, name := range names {
		data, err := fixtures.ReadFile(name)
		assert.NoError(t, err)
		files["example/"+name] = string(data)
	}
	dir, cleanup, err := analysistest.WriteFiles(files)
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	nolint.Wrap(a)
	analysistest.Run(t, dir, a, "example/testdata")
}

func TestAnalyzer(t *testing.T) {
	t.Parallel()
	a := *nilinterface.Analyzer
	runWrapped(t, &a)
}

func TestAnalyzerUsingInspector(t *testing.T) {
	t.Parallel()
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
	runWrapped(t, analyzer)
}
