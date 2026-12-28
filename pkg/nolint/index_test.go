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
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestParseDirective(t *testing.T) {
	t.Parallel()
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

func TestSpacedDirectiveInDocComments(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", `// nolint:SA5009, printf
package p

// nolint:U1000
var x int

// nolint:probe
func f() {
	// nolint:U1000
	println(x)
}

var y int // nolint:U1000
`, parser.ParseComments)
	assert.NoError(t, err)
	index := buildIndex([]*ast.File{file}, fset, false)
	check.True(t, index.matches(file.End(), "SA5009"))
	check.True(t, index.matches(file.End(), "printf"))
	check.True(t, index.matches(file.Decls[0].Pos(), "U1000"))
	check.False(t, index.matches(file.Decls[0].Pos(), "u1000"))
	check.False(t, index.matches(file.Decls[1].Pos(), "probe"))
	check.False(t, index.matches(file.Decls[1].(*ast.FuncDecl).Body.List[0].Pos(), "U1000"))
	check.False(t, index.matches(file.Decls[2].Pos(), "U1000"))
}

func TestTrailingDirectiveOnBlockOpenerDoesNotAttachForward(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", "//nolint:probe\npackage p\nvar Value = 1\n// trailing comment\n", parser.ParseComments)
	assert.NoError(t, err)
	tokenFile := fset.File(file.Pos())
	index := buildIndex([]*ast.File{file}, fset, false)
	assert.True(t, index.matches(token.Pos(tokenFile.Base()+tokenFile.Size()), "probe"))
}

func TestWrapRestoresReporterAndDoesNotSuppressInvalidPosition(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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

func TestSharedIndex(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"p/a.go": "package p\nvar x int //nolint:a,b"})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	for _, cfg := range []*Validation{nil, {}, {AllowUnused: true}} {
		t.Logf("validation: %+v", cfg)
		a, b := &analysis.Analyzer{Name: "a"}, &analysis.Analyzer{Name: "b"}
		roots := []*analysis.Analyzer{a, b}
		directives := New()
		directives.AttenuateAnalyzers(roots)
		indexer := a.Requires[0]
		assert.True(t, b.Requires[0] == indexer)
		if cfg != nil {
			assert.True(t, directives.Validator(roots, *cfg).Requires[0] == indexer)
		}
		actions := analysistest.Run(t, dir, indexer, "p")
		index := actions[0].Action.Result.(*directiveIndex)
		d := index.files[0].directives[0]
		assert.Equal(t, cfg != nil && !cfg.AllowUnused, d.used != nil)
	}
}

func TestLintDirectiveParsing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text        string
		names       []string
		explanation string
		malformed   bool
		candidate   bool
	}{
		{"//nolint:probe", []string{"probe"}, "", false, true},
		{"//nolint: probe, other // reason", []string{"probe", "other"}, "reason", false, true},
		{"//nolint:probe //   ", []string{"probe"}, "", false, true},
		{"//nolint", nil, "", false, true},
		{"//nolint // reason", nil, "reason", false, true},
		{"//nolint:", nil, "", true, true},
		{"//nolint:probe,", nil, "", true, true},
		{"//nolint:probe,,other", nil, "", true, true},
		{"//nolint:probe typo", nil, "", true, true},
		{"//nolint:probe,probe", []string{"probe"}, "", true, true},
		{"//nolint:probe,other:extra", []string{"probe", "other:extra"}, "", true, true},
		{"//nolint :probe", nil, "", true, true},
		{"// nolint:probe", nil, "", true, true},
		{"//nolinting:probe", nil, "", false, false},
		{"// nolint directives are useful", nil, "", false, false},
	} {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			d, ok := parseDirective(tc.text)
			check.Equal(t, tc.candidate, ok)
			if !check.True(t, slices.Equal(tc.names, d.names)) {
				t.Logf("names: want %q, got %q", tc.names, d.names)
			}
			check.Equal(t, tc.malformed, d.malformed)
			check.Equal(t, tc.explanation, d.explanation)
		})
	}
}
