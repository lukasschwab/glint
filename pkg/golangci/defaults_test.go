package golangci

import (
	"embed"
	"fmt"
	"testing"

	"github.com/lukasschwab/glint/internal/testfixture"
	"github.com/lukasschwab/glint/pkg/nolint"
	"github.com/peterldowns/testy/assert"
	"github.com/peterldowns/testy/check"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/src
var fixtures embed.FS

func TestUnused(t *testing.T) {
	a := unusedAnalyzer()
	nolint.Wrap(a)
	analysistest.Run(t, testfixture.Dir(t, fixtures), a, "U1000")
}

func TestDefaultAnalyzersCoverGolangCIDefaultFamilies(t *testing.T) {
	var names []string
	for _, analyzer := range DefaultAnalyzers() {
		check.NotIn(t, analyzer.Name, names)
		names = append(names, analyzer.Name)
	}

	for _, name := range []string{"hostport", "waitgroup", "inline", "SA9010"} {
		check.In(t, name, names)
	}
	for i := 1; i <= 12; i++ {
		check.In(t, fmt.Sprintf("QF%04d", 1000+i), names)
	}
	for _, name := range []string{
		"ST1001", "ST1005", "ST1006", "ST1008", "ST1011", "ST1012",
		"ST1013", "ST1015", "ST1017", "ST1018", "ST1019", "ST1023",
	} {
		check.In(t, name, names)
	}
	for _, name := range []string{"ST1000", "ST1003", "ST1016", "ST1020", "ST1021", "ST1022"} {
		check.NotIn(t, name, names)
	}
	for _, name := range []string{"loopclosure", "scannererr", "sqlrowserr", "SA5011"} {
		check.NotIn(t, name, names)
	}
}

// A config outside the analyzed package must not change diagnostics or introduce
// inputs invisible to Go's analysis cache.
func TestStaticcheckIgnoresConfigFiles(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"staticcheck.conf": `dot_import_whitelist = ["fmt"]`,
		"example/example.go": `package example
import . "fmt" // want "should not use dot imports"
func Hello() { Println("hello") }
`,
		"example/staticcheck.conf": `dot_import_whitelist = ["fmt"]`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	for _, a := range DefaultAnalyzers() {
		if a.Name == "ST1001" {
			analysistest.Run(t, dir, a, "example")
			return
		}
	}
	t.Fatal("ST1001 missing from default analyzers")
}
