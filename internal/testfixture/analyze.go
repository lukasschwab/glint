package testfixture

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/checker"
	"golang.org/x/tools/go/packages"
)

// Analyze runs the analyzer graph on the self-contained package formed by
// all .go files at the root of sources. Use fs.Sub to select a directory.
// The checker does not route Pass.ReadFile through sources. Use Dir and
// analysistest for file-reading analyzers, imports, or build constraints.
func Analyze(t *testing.T, sources fs.FS, analyzers ...*analysis.Analyzer) []*checker.Action {
	t.Helper()
	entries, err := fs.ReadDir(sources, ".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var files []string
	var syntax []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		data, err := fs.ReadFile(sources, name)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, name, data, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, name)
		syntax = append(syntax, f)
	}
	if len(files) == 0 {
		t.Fatal("no Go files at fixture root")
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
