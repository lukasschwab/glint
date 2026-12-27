package nolint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/tools/go/analysis"
)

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
			l := new(lintIndex)
			names, _ := l.add(&ast.Comment{Text: tc.text, Slash: 1})
			if !slices.Equal(names, tc.names) || (len(l.directives) != 0) != tc.candidate {
				t.Fatalf("names=%v directives=%v", names, l.directives)
			}
			if tc.candidate && (l.directives[0].malformed != tc.malformed || l.directives[0].explanation != tc.explanation) {
				t.Errorf("directive=%+v", l.directives[0])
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
	analyzers := newTestLint(LintConfig{
		RequireSpecific: true, RequireExplanation: true, AllowNoExplanation: []string{"probe"},
	})
	// The real Main wrapper must not replace the tracked reporting wrapper.
	WrapAll(analyzers)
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
	analyzers := newTestLint(LintConfig{AllowUnused: true, RequireExplanation: true})
	if len(analyzers[2].Requires) != 1 {
		t.Fatal("AllowUnused should not require diagnostic roots")
	}
	got := runTestLint(t, analyzers, "package p\nvar neither = 1 //nolint:probe\nvar probeOne = 2 //nolint:probe // ok\n")
	if !reflect.DeepEqual(got, map[string][]string{"nolintlint": {"2:nolint directive requires an explanation"}}) {
		t.Errorf("got %v", got)
	}
}

func TestLintFlagSelection(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"-other=false", "unit.cfg"}, []string{"nolintindex", "probe"}},
		{[]string{"-probe=false", "-probe=true", "-nolintlint", "unit.cfg"}, []string{"nolintindex", "probe"}},
		{[]string{"-nolintlint", "unit.cfg"}, []string{"nolintindex"}},
		{[]string{"-probe", "unit.cfg"}, []string{"nolintindex"}},
		{[]string{"-nolintlint=false", "unit.cfg"}, []string{"nolintindex"}},
		{[]string{"-probe.value", "-other=false", "unit.cfg"}, []string{"nolintindex", "probe", "other"}},
		{[]string{"-probe.value=-other=false", "--other=false", "unit.cfg"}, []string{"nolintindex", "probe"}},
	} {
		analyzers := newTestLint(LintConfig{})
		value := analyzers[0].Flags.String("value", "", "test string flag")
		ConfigureLint(analyzers, tc.args)
		var got []string
		for _, req := range analyzers[2].Requires {
			got = append(got, req.Name)
		}
		if !slices.Equal(tc.want, got) || *value != "" {
			t.Errorf("args %v: got %v, flag value %q; want %v", tc.args, got, *value, tc.want)
		}
	}
}

func TestLintDisabledAnalyzerNotUnused(t *testing.T) {
	analyzers := newTestLint(LintConfig{})
	ConfigureLint(analyzers, []string{"-other=false", "unit.cfg"})
	got := runTestLint(t, []*analysis.Analyzer{analyzers[0], analyzers[2]}, "package p\nvar probeOne = 1 //nolint:probe,other,unknown\n")
	if !reflect.DeepEqual(got, map[string][]string{"nolintlint": {"2:unused nolint directive for unknown"}}) {
		t.Errorf("got %v", got)
	}
}

func newTestLint(cfg LintConfig) []*analysis.Analyzer {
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
	return EnableLint(analyzers, cfg)
}

// Run the shared prerequisite, concurrent analyzer roots, and then the final
// checker with the same pass shape and ordering as a real analysis driver.
func runTestLint(t *testing.T, analyzers []*analysis.Analyzer, source string) map[string][]string {
	t.Helper()
	if err := analysis.Validate(analyzers); err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "test.go", source, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	lint := analyzers[len(analyzers)-1]
	indexer := lint.Requires[0]
	base := analysis.Pass{Fset: fset, Files: []*ast.File{file}}
	result, err := indexer.Run(&base)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	reports := make(map[string][]string)
	run := func(a *analysis.Analyzer) {
		pass := base
		pass.Analyzer = a
		pass.ResultOf = map[*analysis.Analyzer]any{indexer: result}
		pass.Report = func(d analysis.Diagnostic) {
			mu.Lock()
			defer mu.Unlock()
			line := fset.PositionFor(d.Pos, false).Line
			reports[a.Name] = append(reports[a.Name], fmt.Sprintf("%d:%s", line, d.Message))
		}
		if _, err := a.Run(&pass); err != nil {
			t.Error(err)
		}
	}
	var wg sync.WaitGroup
	for _, a := range analyzers[:len(analyzers)-1] {
		wg.Go(func() { run(a) })
	}
	wg.Wait()
	run(lint)
	return reports
}
