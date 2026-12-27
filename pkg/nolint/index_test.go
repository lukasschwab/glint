package nolint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/peterldowns/testy/assert"
	"github.com/peterldowns/testy/check"
	"golang.org/x/tools/go/analysis"
)

func TestParseDirective(t *testing.T) {
	for _, test := range []struct {
		comment  string
		analyzer string
		matches  bool
	}{
		{"//nolint:probe", "probe", true},
		{"//nolint: probe, other // reason", "probe", true},
		{"//nolint:other", "probe", false},
		{"//nolint:probe typo", "probe", false},
		{"//nolint:probe, other typo", "probe", false},
		{"//nolint:file:probe", "probe", false},
		{"//nolint:prober", "probe", false},
	} {
		d, _ := parseDirective(test.comment)
		got := slices.Contains(d.names, test.analyzer)
		if !check.Equal(t, test.matches, got) {
			t.Logf("parseDirective(%q) contains %q", test.comment, test.analyzer)
		}
	}
}

func TestTrailingDirectiveOnBlockOpenerDoesNotAttachForward(t *testing.T) {
	fset := token.NewFileSet()
	commentColumn := len("\tfor { ") + 1
	source := "package p\nfunc f() {\n\tfor { //nolint:probe\n" +
		strings.Repeat(" ", commentColumn-1) + "main(nil)\n\t\tbreak\n\t}\n}\n"
	file, err := parser.ParseFile(fset, "test.go", source, parser.ParseComments)
	assert.NoError(t, err)
	var call *ast.CallExpr
	ast.Inspect(file, func(node ast.Node) bool {
		if candidate, ok := node.(*ast.CallExpr); ok {
			call = candidate
		}
		return true
	})
	assert.NotNil(t, call)
	index := buildIndex([]*ast.File{file}, fset, false)
	assert.False(t, index.matches(call.Pos(), "probe"))
}

func TestFileScopeIncludesTrailingComments(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", "//nolint:probe\npackage p\nvar Value = 1\n// trailing comment\n", parser.ParseComments)
	assert.NoError(t, err)
	tokenFile := fset.File(file.Pos())
	index := buildIndex([]*ast.File{file}, fset, false)
	assert.True(t, index.matches(token.Pos(tokenFile.Base()+tokenFile.Size()), "probe"))
}

func TestWrapRestoresReporterAndDoesNotSuppressInvalidPosition(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", "//nolint:probe\npackage p\nvar Value = 1\n", parser.ParseComments)
	assert.NoError(t, err)
	var reports []analysis.Diagnostic
	pass := &analysis.Pass{
		Fset:  fset,
		Files: []*ast.File{file},
		Report: func(diagnostic analysis.Diagnostic) {
			reports = append(reports, diagnostic)
		},
	}
	analyzer := &analysis.Analyzer{
		Name: "probe",
		Run: func(pass *analysis.Pass) (any, error) {
			pass.Report(analysis.Diagnostic{Message: "no position"})
			pass.Report(analysis.Diagnostic{Pos: file.Pos(), Message: "file position"})
			return nil, nil
		},
	}
	Wrap(analyzer)
	for range 2 {
		_, err := analyzer.Run(pass)
		assert.NoError(t, err)
	}
	pass.Report(analysis.Diagnostic{Message: "after run"})
	assert.Equal(t, 3, len(reports))
}

func TestWrapFiltersSuggestedFixesWithTheirDiagnostics(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", "package p\nvar suppressed = 1 //nolint:probe\nvar unsuppressed = 2\n", parser.ParseComments)
	assert.NoError(t, err)
	var literals []*ast.BasicLit
	ast.Inspect(file, func(node ast.Node) bool {
		if literal, ok := node.(*ast.BasicLit); ok {
			literals = append(literals, literal)
		}
		return true
	})
	assert.Equal(t, 2, len(literals))
	var reports []analysis.Diagnostic
	pass := &analysis.Pass{
		Fset:  fset,
		Files: []*ast.File{file},
		Report: func(diagnostic analysis.Diagnostic) {
			reports = append(reports, diagnostic)
		},
	}
	analyzer := &analysis.Analyzer{
		Name: "probe",
		Run: func(pass *analysis.Pass) (any, error) {
			for _, literal := range literals {
				pass.Report(analysis.Diagnostic{
					Pos:     literal.Pos(),
					Message: "replace " + literal.Value,
					SuggestedFixes: []analysis.SuggestedFix{{
						Message:   "replace " + literal.Value,
						TextEdits: []analysis.TextEdit{{Pos: literal.Pos(), End: literal.End(), NewText: []byte("replace-" + literal.Value)}},
					}},
				})
			}
			return nil, nil
		},
	}
	Wrap(analyzer)
	_, err = analyzer.Run(pass)
	assert.NoError(t, err)
	assert.Equal(t, 1, len(reports))
	assert.Equal(t, "replace 2", reports[0].Message)
	assert.Equal(t, 1, len(reports[0].SuggestedFixes))
	edits := reports[0].SuggestedFixes[0].TextEdits
	assert.GreaterThan(t, len(edits), 0)
	assert.Equal(t, "replace-2", string(edits[0].NewText))
}
