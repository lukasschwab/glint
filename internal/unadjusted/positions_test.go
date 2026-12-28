package unadjusted

import (
	"go/parser"
	"go/token"
	"slices"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis"
)

func TestFiles(t *testing.T) {
	t.Parallel()

	// Two input files map different declarations to the same location.
	pass := &analysis.Pass{Fset: token.NewFileSet()}
	for _, name := range []string{"a.go", "b.go"} {
		file, err := parser.ParseFile(pass.Fset, name, `package p
//line shared.go:100:9
    var _ = 1
`, 0)
		assert.NoError(t, err)
		pass.Files = append(pass.Files, file)
	}
	slices.Reverse(pass.Files) // Don't assume files arrive in token order.

	result, err := Analyzer.Run(pass)
	assert.NoError(t, err)
	files := result.(Files)
	for _, file := range pass.Files {
		pos := file.Decls[0].Pos()
		adjusted := pass.Fset.Position(pos)
		assert.Equal(t, "shared.go", adjusted.Filename)
		assert.Equal(t, 100, adjusted.Line)
		assert.Equal(t, 13, adjusted.Column)

		got := files.Fset.Position(pos)
		assert.Equal(t, pass.Fset.PositionFor(pos, false), got)
		original := files.Originals[got.Filename]
		assert.True(t, original == pass.Fset.File(pos))
		assert.Equal(t, pos, original.Pos(got.Offset))
		assert.Equal(t, pos, original.LineStart(got.Line)+token.Pos(got.Column-1))
	}
}
