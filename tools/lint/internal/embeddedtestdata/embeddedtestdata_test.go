package embeddedtestdata

import (
	_ "embed"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/example.go
var example string

func TestAnalyzer(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"example/example.go": example,
		analysistestPath + "/stub.go": `package analysistest
func TestData() string { return "" }
func Run(t any, dir string, a any, patterns ...string) {}
func RunWithSuggestedFixes(t any, dir string, a any, patterns ...string) {}
func WriteFiles(map[string]string) (string, func(), error) { panic("stub") }
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, Analyzer, "example")
}
