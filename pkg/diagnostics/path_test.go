package diagnostics

import (
	"go/token"
	"regexp"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis"
)

func TestPath(t *testing.T) {
	t.Parallel()
	pass := &analysis.Pass{Fset: token.NewFileSet()}
	file := parseFile(t, pass.Fset, "input.go", `package p
var A int
//line source.go:3
var B int
//line source.tmpl:3
var C int
`)
	input := Path(regexp.MustCompile(`^input\.go$`))
	mapped := Path(regexp.MustCompile(`^source\.go$`))
	for i, decl := range file.Decls {
		d := analysis.Diagnostic{Pos: decl.Pos()}
		assert.Equal(t, i != 1, input(pass, d))
		assert.Equal(t, i == 1, mapped(pass, d))
	}
}

func TestPathMissingPosition(t *testing.T) {
	t.Parallel()
	match := Path(regexp.MustCompile(`.*`))
	d := analysis.Diagnostic{Pos: 1}
	assert.False(t, match(nil, d))
	assert.False(t, match(&analysis.Pass{}, d))
	assert.False(t, match(&analysis.Pass{Fset: token.NewFileSet()}, analysis.Diagnostic{}))
}
