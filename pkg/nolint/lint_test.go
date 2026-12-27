package nolint

import (
	"fmt"
	"go/ast"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/lukasschwab/glint/internal/testfixture"
	"golang.org/x/tools/go/analysis"
)

func TestSharedIndex(t *testing.T) {
	for _, cfg := range []*Validation{nil, {}, {AllowUnused: true}} {
		a, b := &analysis.Analyzer{Name: "a"}, &analysis.Analyzer{Name: "b"}
		roots := ConfigureAnalyzers([]*analysis.Analyzer{a, b}, cfg)
		if (len(roots) == 3) != (cfg != nil) || a.Requires[0] != b.Requires[0] {
			t.Fatal("expected a shared index and an optional validation root")
		}
		indexer := a.Requires[0]
		actions := testfixture.Analyze(t, fstest.MapFS{
			"a.go": {Data: []byte("package p\nvar x int //nolint:a,b")},
		}, indexer)
		index := actions[0].Result.(*directiveIndex)
		d := index.files[0].directives[0]
		if (d.used != nil) != (cfg != nil && !cfg.AllowUnused) {
			t.Fatalf("unexpected usage tracking for %+v", cfg)
		}
	}
}

func TestLintDirectiveParsing(t *testing.T) {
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
			d, ok := parseDirective(tc.text)
			if ok != tc.candidate || !slices.Equal(d.names, tc.names) || d.malformed != tc.malformed || d.explanation != tc.explanation {
				t.Errorf("directive=%+v, candidate=%t", d, ok)
			}
		})
	}
}

func TestLintUsageAndPolicy(t *testing.T) {
	source := `package p
var probeOne = 1 //nolint:probe,other // intentional partial use
var bothOne = 2 //nolint:probe,other
var probeTwo = 3 //nolint:probe
var neither = 4 //nolint:unknown // unknown name
var probeThree = 5 //nolint:probe,
var bare = 6 //nolint
var otherOne = 7 //nolint:other //
//nolint:probe // enclosing scope
func f() {
	var probeFour = 1 //nolint:probe // overlapping suppression
	_ = probeFour
}
var probeFive = 8
`
	analyzers := newTestLint(Validation{
		RequireSpecific: true, RequireExplanation: true, AllowNoExplanation: []string{"probe"},
	})
	got := runTestLint(t, analyzers, source)
	want := map[string][]string{
		"probe":      {"6:probe finding", "14:probe finding"},
		"nolintlint": {"2:unused nolint directive for other", "3:nolint directive requires an explanation", "5:unused nolint directive for unknown", "6:malformed nolint directive", "7:nolint directive must specify an analyzer", "7:nolint directive requires an explanation", "8:nolint directive requires an explanation"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	// Running the same analyzers in another package must not reuse usage.
	got = runTestLint(t, analyzers, "package p\nvar neither = 1 //nolint:probe\n")
	if !reflect.DeepEqual(got, map[string][]string{"nolintlint": {"2:unused nolint directive for probe"}}) {
		t.Errorf("second package: %v", got)
	}
}

func TestLintAllowUnused(t *testing.T) {
	analyzers := newTestLint(Validation{AllowUnused: true, RequireExplanation: true})
	if len(analyzers[2].Requires) != 1 {
		t.Fatal("AllowUnused should not require diagnostic roots")
	}
	got := runTestLint(t, analyzers, "package p\nvar neither = 1 //nolint:probe\nvar probeOne = 2 //nolint:probe // ok\n")
	if !reflect.DeepEqual(got, map[string][]string{"nolintlint": {"2:nolint directive requires an explanation"}}) {
		t.Errorf("got %v", got)
	}
}

func newTestLint(cfg Validation) []*analysis.Analyzer {
	var analyzers []*analysis.Analyzer
	for _, name := range []string{"probe", "other"} {
		a := &analysis.Analyzer{Name: name, Doc: "test analyzer"}
		a.Run = func(pass *analysis.Pass) (any, error) {
			if pass.Analyzer != a {
				panic("analyzer identity changed")
			}
			for _, file := range pass.Files {
				ast.Inspect(file, func(node ast.Node) bool {
					if spec, ok := node.(*ast.ValueSpec); ok {
						for _, ident := range spec.Names {
							if strings.HasPrefix(ident.Name, name) || strings.HasPrefix(ident.Name, "both") {
								pass.Reportf(ident.Pos(), "%s finding", name)
							}
						}
					}
					return true
				})
			}
			return nil, nil
		}
		analyzers = append(analyzers, a)
	}
	return ConfigureAnalyzers(analyzers, &cfg)
}

func runTestLint(t *testing.T, analyzers []*analysis.Analyzer, source string) map[string][]string {
	t.Helper()
	reports := make(map[string][]string)
	files := fstest.MapFS{"test.go": {Data: []byte(source)}}
	for _, root := range testfixture.Analyze(t, files, analyzers...) {
		for _, d := range root.Diagnostics {
			line := root.Package.Fset.PositionFor(d.Pos, false).Line
			name := root.Analyzer.Name
			reports[name] = append(reports[name], fmt.Sprintf("%d:%s", line, d.Message))
		}
	}
	return reports
}
