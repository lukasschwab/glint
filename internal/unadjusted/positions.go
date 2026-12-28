// Package unadjusted maps reports from linters that return token.Position
// rather than token.Pos back to the source understood by go/analysis.
package unadjusted

import (
	"go/token"
	"maps"
	"reflect"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// Analyzer builds one unadjusted file set per package for all dependent linters.
var Analyzer = &analysis.Analyzer{
	Name:       "unadjusted",
	Doc:        "index original source files without line directive adjustments",
	ResultType: reflect.TypeFor[Files](),
	Run:        run,
}

// Files is shared across adapters and must be treated as read-only.
type Files struct {
	Fset      *token.FileSet
	Originals map[string]*token.File
}

func run(pass *analysis.Pass) (any, error) {
	files := make(map[string]*token.File, len(pass.Files))
	for _, f := range pass.Files {
		tf := pass.Fset.File(f.Pos())
		files[tf.Name()] = tf
	}
	// Preserve bases and line tables so both sets agree on token.Pos,
	// even when the input files are out of order.
	ordered := slices.SortedFunc(maps.Values(files), func(a, b *token.File) int {
		return a.Base() - b.Base()
	})
	fset := token.NewFileSet()
	for _, f := range ordered {
		fset.AddFile(f.Name(), f.Base(), f.Size()).SetLines(f.Lines())
	}
	return Files{Fset: fset, Originals: files}, nil
}
