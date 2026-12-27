package testfixture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"runtime"
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"
)

// Analyze runs the analyzer graph on a self-contained package in memory.
// Use Dir and analysistest for imports, build constraints, or Pass.ReadFile.
func Analyze(t *testing.T, sources map[string]string, analyzers ...*analysis.Analyzer) []*checker.Action {
	t.Helper()
	files := slices.Sorted(maps.Keys(sources))
	if len(files) == 0 {
		t.Fatal("empty test package")
	}
	fset := token.NewFileSet()
	var syntax []*ast.File
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, sources[name], parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		syntax = append(syntax, f)
	}
	info := &types.Info{
		Types:        make(map[ast.Expr]types.TypeAndValue),
		Instances:    make(map[*ast.Ident]types.Instance),
		Defs:         make(map[*ast.Ident]types.Object),
		Uses:         make(map[*ast.Ident]types.Object),
		Implicits:    make(map[ast.Node]types.Object),
		Selections:   make(map[*ast.SelectorExpr]*types.Selection),
		Scopes:       make(map[ast.Node]*types.Scope),
		FileVersions: make(map[*ast.File]string),
	}
	cfg := types.Config{Sizes: types.SizesFor("gc", runtime.GOARCH)}
	pkg, err := cfg.Check("example.org/fixture", fset, syntax, info)
	if err != nil {
		t.Fatal(err)
	}
	input := &packages.Package{
		ID: pkg.Path(), PkgPath: pkg.Path(), Name: pkg.Name(),
		Fset: fset, Syntax: syntax, GoFiles: files, CompiledGoFiles: files,
		Types: pkg, TypesInfo: info, TypesSizes: cfg.Sizes,
	}
	graph, err := checker.Analyze(analyzers, []*packages.Package{input}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range graph.Roots {
		if root.Err != nil {
			t.Fatalf("%s: %v", root.Analyzer.Name, root.Err)
		}
	}
	return graph.Roots
}
