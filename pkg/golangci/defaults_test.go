package golangci

import (
	"fmt"
	"go/format"
	"testing"

	"github.com/lukasschwab/glint/pkg/nolint"
	"github.com/peterldowns/testy/assert"
	"github.com/peterldowns/testy/check"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
	"honnef.co/go/tools/stylecheck/st1001"
)

func TestUnused(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"U1000/other.go": `package sample

func used() {}

var forgotten int // want "var forgotten is unused"
`,
		"U1000/unused.go": `package sample

func neverCalled() {} // want "func neverCalled is unused"

func suppressed() {} //nolint:U1000

func Exported[T any]() { used() }
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)

	a := unusedAnalyzer()
	nolint.Wrap(a)
	analysistest.Run(t, dir, a, "U1000")
}

func TestUnusedAfterGofmt(t *testing.T) {
	t.Parallel()
	src, err := format.Source([]byte(`package sample

// unusedFunc is reserved for future use.
//
//nolint:U1000 // reserved
func unusedFunc() {}

type Exported struct {
//nolint:U1000 // reserved
field int
}

var (
//nolint:U1000 // reserved
unusedVar int
)
`))
	assert.NoError(t, err)
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"p/p.go": string(src)})
	assert.NoError(t, err)
	t.Cleanup(cleanup)

	a := unusedAnalyzer()
	roots := []*analysis.Analyzer{a}
	directives := nolint.New()
	directives.AttenuateAnalyzers(roots)
	validator := directives.Validator(roots, nolint.Validation{RequireExplanation: true})
	analysistest.Run(t, dir, a, "p")
	analysistest.Run(t, dir, validator, "p")
}

func TestDefaultAnalyzersCoverGolangCIDefaultFamilies(t *testing.T) {
	// DefaultAnalyzers replaces the shared Staticcheck config analyzer's Run function.
	analyzers := DefaultAnalyzers()
	t.Parallel()
	var names []string
	for _, analyzer := range analyzers {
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

// A config outside the analyzed package must not change diagnostics or introduce
// inputs invisible to Go's analysis cache.
func TestStaticcheckIgnoresConfigFiles(t *testing.T) {
	// DefaultAnalyzers replaces the shared Staticcheck config analyzer's Run function.
	DefaultAnalyzers()
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"staticcheck.conf": `dot_import_whitelist = ["fmt"]`,
		"example/example.go": `package example
import . "fmt" // want "should not use dot imports"
func Hello() { Println("hello") }
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)

	analysistest.Run(t, dir, st1001.Analyzer, "example")
}
