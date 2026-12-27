package glint

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/lukasschwab/glint/internal/testfixture"
	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/assign"
	"golang.org/x/tools/go/analysis/passes/printf"
)

func TestIndividualSuppressions(t *testing.T) {
	const partial = "func f(x int) { x = x } //nolint:assign,printf // intentional"
	for _, tc := range []struct {
		name, source, disabled, wantAnalyzer, wantMessage string
	}{
		{"partial", partial, "", "nolintlint", "unused nolint directive for printf"},
		{"disabled check", partial, "printf", "", ""},
		{"disabled and unknown", "func f() {} //nolint:printf,unknown // intentional", "printf", "nolintlint", "unused nolint directive for unknown"},
		{"disabled checker", partial, "nolintlint", "", ""},
		{"used", "func f(x int) { x = x } //nolint:assign // intentional", "", "", ""},
		{"unsuppressed", "func f(x int) { x = x }", "", "assign", "self-assignment of x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// ConfigureAnalyzers mutates analyzers. Keep the upstream singletons pristine.
			a, p := *assign.Analyzer, *printf.Analyzer
			roots := nolint.ConfigureAnalyzers([]*analysis.Analyzer{&a, &p}, &nolint.Validation{
				RequireSpecific: true, RequireExplanation: true,
			})

			if tc.disabled != "" {
				limitValidation(roots, []string{"-" + tc.disabled + "=false", "unit.cfg"})
				// The driver also drops the disabled root itself.
				roots = slices.DeleteFunc(roots, func(a *analysis.Analyzer) bool {
					return a.Name == tc.disabled
				})
			}
			files := fstest.MapFS{
				"a.go": {Data: []byte("package p\n" + tc.source)},
				"b.go": {Data: []byte("package p\nfunc g(y int) { y = y } //nolint:assign // intentional")},
			}
			found := false
			for _, root := range testfixture.Analyze(t, files, roots...) {
				for _, d := range root.Diagnostics {
					pos := root.Package.Fset.Position(d.Pos)
					if found || pos.Filename != "a.go" || pos.Line != 2 || root.Analyzer.Name != tc.wantAnalyzer || d.Message != tc.wantMessage {
						t.Errorf("unexpected %s at %s: %s", root.Analyzer.Name, pos, d.Message)
					}
					found = true
				}
			}
			if !found && tc.wantAnalyzer != "" {
				t.Errorf("missing %s: %s", tc.wantAnalyzer, tc.wantMessage)
			}
		})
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
		analyzers := nolint.ConfigureAnalyzers([]*analysis.Analyzer{{Name: "probe"}, {Name: "other"}}, &nolint.Validation{})
		value := analyzers[0].Flags.String("value", "", "test string flag")
		limitValidation(analyzers, tc.args)
		var got []string
		for _, req := range analyzers[2].Requires {
			got = append(got, req.Name)
		}
		if !slices.Equal(tc.want, got) || *value != "" {
			t.Errorf("args %v: got %v, flag value %q; want %v", tc.args, got, *value, tc.want)
		}
	}
}
