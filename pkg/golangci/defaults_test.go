package golangci

import (
	"embed"
	"fmt"
	"testing"

	"github.com/lukasschwab/glint/internal/testfixture"
	"github.com/lukasschwab/glint/pkg/nolint"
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
	for name := range golangciDisabledStyleAnalyzers {
		check.NotIn(t, name, names)
	}
	for _, name := range []string{"loopclosure", "scannererr", "sqlrowserr", "SA5011"} {
		check.NotIn(t, name, names)
	}
}
