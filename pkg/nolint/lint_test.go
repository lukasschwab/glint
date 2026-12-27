package nolint

import (
	"slices"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/assign"
	"golang.org/x/tools/go/analysis/passes/printf"
)

func TestSharedIndex(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"p/a.go": "package p\nvar x int //nolint:a,b"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	for _, cfg := range []*Validation{nil, {}, {AllowUnused: true}} {
		a, b := &analysis.Analyzer{Name: "a"}, &analysis.Analyzer{Name: "b"}
		roots := AttenuateAnalyzers([]*analysis.Analyzer{a, b}, cfg)
		if (len(roots) == 3) != (cfg != nil) || a.Requires[0] != b.Requires[0] {
			t.Fatal("expected a shared index and an optional validation root")
		}
		indexer := a.Requires[0]
		actions := analysistest.Run(t, dir, indexer, "p")
		index := actions[0].Action.Result.(*directiveIndex)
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
	roots := AttenuateAnalyzers([]*analysis.Analyzer{&a, &p}, &Validation{
		RequireSpecific: true, RequireExplanation: true, AllowNoExplanation: []string{"assign"},
	})
	// Only the validator is a root. Check the underlying assign findings
	// separately: the malformed and unsuppressed assignments must survive.
	results := analysistest.Run(t, dir, roots[2], "p", "q")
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
	roots := AttenuateAnalyzers([]*analysis.Analyzer{&a}, &Validation{AllowUnused: true, RequireExplanation: true})
	if len(roots[1].Requires) != 1 {
		t.Fatal("AllowUnused should not require diagnostic roots")
	}
	analysistest.Run(t, dir, roots[1], "p")
}
