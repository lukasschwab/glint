package hermeticanalysis

import (
	_ "embed"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/analysis.go
var analysisStub string

//go:embed testdata/runs.go
var runs string

//go:embed testdata/named.go
var named string

func TestAnalyzer(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"golang.org/x/tools/go/analysis/analysis.go": analysisStub,
		"runs/runs.go":  runs,
		"runs/named.go": named,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, Analyzer, "runs")
}
