package glint

import (
	"slices"
	"testing"

	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"golang.org/x/tools/go/analysis/passes/assign"
	"golang.org/x/tools/go/analysis/passes/printf"
)

func TestDisabledAnalyzerIsNotUnused(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"p/p.go": `package p
func f(x int) { x = x } //nolint:assign,printf,unknown // want "unused nolint directive for unknown"
`})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	a, p := *assign.Analyzer, *printf.Analyzer
	roots := nolint.ConfigureAnalyzers([]*analysis.Analyzer{&a, &p}, &nolint.Validation{})
	limitValidation(roots, []string{"-printf=false", "unit.cfg"})
	analysistest.Run(t, dir, roots[2], "p")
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
