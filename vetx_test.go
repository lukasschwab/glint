package glint

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/tools/go/analysis"
)

type vetxFact struct{}

func (*vetxFact) AFact() {}

func TestVetxOnlyAnalyzersPreservesProducersAndFlags(t *testing.T) {
	prereq := &analysis.Analyzer{Name: "prereq", Doc: "prerequisite", Run: func(*analysis.Pass) (any, error) { return nil, nil }}
	producer := &analysis.Analyzer{
		Name:      "producer",
		Doc:       "fact producer",
		FactTypes: []analysis.Fact{new(vetxFact)},
		Requires:  []*analysis.Analyzer{prereq},
		Run:       func(*analysis.Pass) (any, error) { return nil, nil },
	}
	helper := &analysis.Analyzer{Name: "helper", Doc: "diagnostic helper", Run: func(*analysis.Pass) (any, error) { return nil, nil }}
	bridge := &analysis.Analyzer{Name: "bridge", Doc: "diagnostic bridge", Requires: []*analysis.Analyzer{producer}, Run: func(*analysis.Pass) (any, error) { return nil, nil }}
	rootRan := false
	root := &analysis.Analyzer{
		Name:     "root",
		Doc:      "diagnostic root",
		Requires: []*analysis.Analyzer{helper, bridge},
		Run:      func(*analysis.Pass) (any, error) { rootRan = true; return nil, nil },
	}
	root.Flags.Init("root", flag.ContinueOnError)
	root.Flags.Bool("verbose", false, "keep the flag")

	standalone := &analysis.Analyzer{Name: "standalone", Doc: "no facts", Run: func(*analysis.Pass) (any, error) { return nil, nil }}
	original := []*analysis.Analyzer{producer, root, standalone}

	cfg := filepath.Join(t.TempDir(), "vet.cfg")
	if err := os.WriteFile(cfg, []byte(`{"VetxOnly":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := vetxOnlyAnalyzers(original, []string{"-json", cfg})
	if len(got) != len(original) {
		t.Fatalf("got %d analyzers, want %d", len(got), len(original))
	}
	if got[0] != producer {
		t.Fatal("fact-producing root was not preserved unchanged")
	}
	if got[2] != standalone {
		t.Fatal("diagnostic-only root without fact producers was replaced")
	}
	if got[1] == root {
		t.Fatal("diagnostic-only root with a fact producer was not isolated")
	}
	if got[1].Name != root.Name {
		t.Fatalf("filtered root name = %q, want %q", got[1].Name, root.Name)
	}
	if got[1].Flags.Lookup("verbose") != root.Flags.Lookup("verbose") {
		t.Fatal("filtered root lost its analyzer flag")
	}
	if len(got[1].Requires) != 1 || got[1].Requires[0] != producer {
		t.Fatalf("filtered root requires %v, want only the fact producer", got[1].Requires)
	}
	if len(producer.Requires) != 1 || producer.Requires[0] != prereq {
		t.Fatal("fact producer's prerequisites were mutated")
	}
	if len(root.Requires) != 2 || root.Requires[0] != helper || root.Requires[1] != bridge {
		t.Fatal("original analyzer graph was mutated")
	}
	if _, err := got[1].Run(nil); err != nil || rootRan {
		t.Fatalf("filtered root ran its original analysis: err=%v ran=%v", err, rootRan)
	}
	if err := analysis.Validate(got); err != nil {
		t.Fatalf("filtered analyzers are invalid: %v", err)
	}

	for name, data := range map[string]string{
		"non-vetx": `{"VetxOnly":false}`,
		"invalid":  `{`,
	} {
		path := filepath.Join(t.TempDir(), name+".cfg")
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		unchanged := vetxOnlyAnalyzers(original, []string{path})
		if len(unchanged) != len(original) {
			t.Fatalf("%s: got %d analyzers, want %d", name, len(unchanged), len(original))
		}
		for i := range original {
			if unchanged[i] != original[i] {
				t.Fatalf("%s: analyzer %d was replaced", name, i)
			}
		}
	}
	if unchanged := vetxOnlyAnalyzers(original, []string{"-flags"}); len(unchanged) != len(original) || unchanged[1] != root {
		t.Fatal("protocol invocation was filtered")
	}
}
