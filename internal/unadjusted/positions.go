// Package unadjusted maps reports from linters that return token.Position
// rather than token.Pos back to the source understood by go/analysis.
package unadjusted

import (
	"go/token"
	"maps"
	"slices"

	"golang.org/x/tools/go/analysis"
)

// Files returns the package's files without //line adjustments and a lookup
// table for the originals. Preserve bases and line tables so both sets agree
// on token.Pos, even when the input files are out of order.
func Files(pass *analysis.Pass) (*token.FileSet, map[string]*token.File) {
	files := make(map[string]*token.File, len(pass.Files))
	for _, f := range pass.Files {
		tf := pass.Fset.File(f.Pos())
		files[tf.Name()] = tf
	}
	ordered := slices.SortedFunc(maps.Values(files), func(a, b *token.File) int {
		return a.Base() - b.Base()
	})
	fset := token.NewFileSet()
	for _, f := range ordered {
		fset.AddFile(f.Name(), f.Base(), f.Size()).SetLines(f.Lines())
	}
	return fset, files
}
