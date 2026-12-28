package contextcheck

import (
	"go/types"
	"testing"

	"github.com/peterldowns/testy/assert"
	"github.com/peterldowns/testy/check"
	"golang.org/x/tools/go/analysis"
)

func TestNewMatchesGolangCIPrerequisites(t *testing.T) {
	t.Parallel()
	analyzer := New("github.com/example/project")
	var requires []string
	for _, required := range analyzer.Requires {
		requires = append(requires, required.Name)
	}
	check.In(t, "buildssa", requires)
	check.In(t, "ctrlflow", requires)
	check.In(t, "inspect", requires)
	check.GreaterThan(t, len(analyzer.FactTypes), 0)

	_, err := analyzer.Run(&analysis.Pass{
		Analyzer: analyzer,
		Pkg:      types.NewPackage("example.com/external", "external"),
	})
	assert.NoError(t, err)
}
