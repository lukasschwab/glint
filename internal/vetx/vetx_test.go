package vetx

import (
	"flag"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis"
)

type vetxFact struct{}

func (*vetxFact) AFact() {}

func TestAnalyzersPreservesProducersAndFlags(t *testing.T) {
	t.Parallel()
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
	assert.NoError(t, os.WriteFile(cfg, []byte(`{"VetxOnly":true}`), 0o600))
	got := Analyzers(original, []string{"-json", cfg})
	assert.Equal(t, len(original), len(got))
	assert.True(t, got[0] == producer)
	assert.True(t, got[2] == standalone)
	assert.True(t, got[1] != root)
	assert.Equal(t, root.Name, got[1].Name)
	assert.True(t, got[1].Flags.Lookup("verbose") == root.Flags.Lookup("verbose"))
	assert.True(t, slices.Equal(got[1].Requires, []*analysis.Analyzer{producer}))
	assert.True(t, slices.Equal(producer.Requires, []*analysis.Analyzer{prereq}))
	assert.True(t, slices.Equal(root.Requires, []*analysis.Analyzer{helper, bridge}))

	_, err := got[1].Run(nil)
	assert.NoError(t, err)
	assert.False(t, rootRan)
	assert.NoError(t, analysis.Validate(got))

	for name, data := range map[string]string{
		"non-vetx": `{"VetxOnly":false}`,
		"invalid":  `{`,
	} {
		t.Logf("checking %s config", name)
		path := filepath.Join(t.TempDir(), name+".cfg")
		assert.NoError(t, os.WriteFile(path, []byte(data), 0o600))
		unchanged := Analyzers(original, []string{path})
		assert.True(t, slices.Equal(original, unchanged))
	}
	unchanged := Analyzers(original, []string{"-flags"})
	assert.Equal(t, len(original), len(unchanged))
	assert.True(t, unchanged[1] == root)
}
