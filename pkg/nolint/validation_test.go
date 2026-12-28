package nolint

import (
	"slices"
	"testing"

	"github.com/lukasschwab/glint/pkg/diagnostics"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/assign"
	"golang.org/x/tools/go/analysis/passes/printf"
)

func TestLineDirectiveSuppression(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"p/source.go": `package p
var A int //nolint:assign
//nolint:assign
func source() {
	println(A)
}
var B int
`,
		"p/generated.go": `package p
func generated(x int) {
//line source.go:2
x = x
//line source.go:5:2
x = x
//line source.go:4
x = x
//line source.go:7
x = x //nolint:assign // want "unused nolint directive for assign"
//line other.tmpl:10
x = x //nolint:assign // want "unused nolint directive for assign"
}
`,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)

	a := *assign.Analyzer
	roots := []*analysis.Analyzer{&a}
	directives := New()
	directives.AttenuateAnalyzers(roots)
	validator := directives.Validator(roots, Validation{})
	results := analysistest.Run(t, dir, validator, "p")
	for _, dep := range results[0].Action.Deps {
		if dep.Analyzer == &a {
			var lines []int
			for _, d := range dep.Diagnostics {
				lines = append(lines, dep.Package.Fset.Position(d.Pos).Line)
			}
			if !slices.Equal(lines, []int{7, 10}) {
				t.Errorf("assign findings on lines %v, want source.go:7 and other.tmpl:10", lines)
			}
			return
		}
	}
	t.Fatal("missing assign prerequisite")
}

func TestLintUsageAndPolicy(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"p/p.go": `package p
func f(x int) {
 x = x //nolint:assign,printf // want "unused nolint directive for printf"
 x = x //nolint:assign
 x = x //nolint:assign, // want "malformed nolint directive"
 x = x
 //nolint:assign // enclosing scope
 {
  x = x //nolint:assign // overlapping suppression
 }
}
var _ = 1 //nolint:unknown // want "unused nolint directive for unknown"
var _ = 2 /* want "must specify an analyzer" "requires an explanation" */ //nolint
`,
		"q/q.go": `package q
var _ = 1 //nolint:assign // want "unused nolint directive for assign"
`,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	a, p := *assign.Analyzer, *printf.Analyzer
	roots := []*analysis.Analyzer{&a, &p}
	directives := New()
	directives.AttenuateAnalyzers(roots)
	validator := directives.Validator(roots, Validation{
		RequireSpecific: true, RequireExplanation: true, AllowNoExplanation: []string{"assign"},
	})
	// Only the validator is a root. Check the underlying assign findings
	// separately: the malformed and unsuppressed assignments must survive.
	results := analysistest.Run(t, dir, validator, "p", "q")
	var lines []int
	for _, result := range results {
		for _, dep := range result.Action.Deps {
			if dep.Analyzer == &a {
				for _, d := range dep.Diagnostics {
					lines = append(lines, dep.Package.Fset.Position(d.Pos).Line)
				}
			}
		}
	}
	if !slices.Equal(lines, []int{5, 6}) {
		t.Errorf("assign findings on lines %v, want [5 6]", lines)
	}
}

func TestFilterBeforeNolint(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"p/p.go": `package p
func f(x, y int) {
	x = x //nolint:assign // want "unused nolint directive for assign"
	y = y //nolint:assign
}
`,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)

	a := *assign.Analyzer
	diagnostics.Filter(&a, func(pass *analysis.Pass, d analysis.Diagnostic) bool {
		return pass.Fset.Position(d.Pos).Line != 3
	})
	roots := []*analysis.Analyzer{&a}
	directives := New()
	directives.AttenuateAnalyzers(roots)
	analysistest.Run(t, dir, directives.Validator(roots, Validation{}), "p")
}

func TestLintAllowUnused(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"p/p.go": `package p
var _ = 1 /* want "requires an explanation" */ //nolint:assign
var _ = 2 //nolint:assign // intentional
`})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	a := *assign.Analyzer
	roots := []*analysis.Analyzer{&a}
	directives := New()
	directives.AttenuateAnalyzers(roots)
	validator := directives.Validator(roots, Validation{AllowUnused: true, RequireExplanation: true})
	if len(validator.Requires) != 1 {
		t.Fatal("AllowUnused should not require diagnostic roots")
	}
	analysistest.Run(t, dir, validator, "p")
}
