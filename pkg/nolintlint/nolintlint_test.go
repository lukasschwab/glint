package nolintlint_test

import (
	"slices"
	"testing"

	"github.com/lukasschwab/glint/internal/testfixture"
	"github.com/lukasschwab/glint/pkg/nolint"
	"github.com/lukasschwab/glint/pkg/nolintlint"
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
		{"disabled checker", partial, "nolintlint", "", ""},
		{"used", "func f(x int) { x = x } //nolint:assign // intentional", "", "", ""},
		{"unsuppressed", "func f(x int) { x = x }", "", "assign", "self-assignment of x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Enable mutates analyzers. Keep the upstream singletons pristine.
			a, p := *assign.Analyzer, *printf.Analyzer
			roots := nolintlint.Enable([]*analysis.Analyzer{&a, &p}, nolintlint.Config{
				RequireSpecific: true, RequireExplanation: true,
			})
			nolint.WrapAll(roots)
			if tc.disabled != "" {
				nolint.ConfigureLint(roots, []string{"-" + tc.disabled + "=false", "unit.cfg"})
				// The driver also drops the disabled root itself.
				roots = slices.DeleteFunc(roots, func(a *analysis.Analyzer) bool {
					return a.Name == tc.disabled
				})
			}
			files := map[string]string{
				"a.go": "package p\n" + tc.source,
				"b.go": "package p\nfunc g(y int) { y = y } //nolint:assign // intentional",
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
