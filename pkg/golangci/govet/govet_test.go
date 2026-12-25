package govet

import (
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inline"
	"golang.org/x/tools/go/analysis/suite/vet"
)

func TestAnalyzers(t *testing.T) {
	got := Analyzers()
	if err := analysis.Validate(got); err != nil {
		t.Fatal(err)
	}
	want := map[*analysis.Analyzer]bool{inline.Analyzer: true}
	for _, a := range vet.Suite {
		if a.Name != "loopclosure" && a.Name != "scannererr" && a.Name != "sqlrowserr" {
			want[a] = true
		}
	}
	for _, a := range got {
		if !want[a] {
			t.Errorf("unexpected or duplicate analyzer %q", a.Name)
		}
		delete(want, a)
	}
	for a := range want {
		t.Errorf("missing analyzer %q", a.Name)
	}
}
