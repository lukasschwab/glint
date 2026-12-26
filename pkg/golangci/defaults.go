// package golangci emulates behaviors from golangci-lint.
package golangci

import (
	"slices"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inline"
	vet "golang.org/x/tools/go/analysis/suite/vet"

	"fillmore-labs.com/vetconfig/adapters/staticcheck"
	"github.com/gordonklaus/ineffassign/pkg/ineffassign"
	"github.com/kisielk/errcheck/errcheck"
)

// DefaultAnalyzers run by golangci-lint when no config is provided; see
// https://golangci-lint.run/usage/linters/#enabled-by-default
// Staticcheck uses compiled-in defaults rather than staticcheck.conf files.
func DefaultAnalyzers() (result []*analysis.Analyzer) {
	// errcheck.Analyzer applies its version's default exclusions itself.
	result = append(result, errcheck.Analyzer)

	result = append(result, DefaultVetAnalyzers...)
	result = append(result, ineffassign.Analyzer)
	checks, err := staticcheck.Analyzers(staticcheck.Settings{
		Checks: []string{"all", "-ST1000", "-ST1003", "-ST1016", "-ST1020", "-ST1021", "-ST1022"},
	})
	if err != nil {
		panic(err)
	}
	result = append(result, checks...)
	result = append(result, unusedAnalyzer())

	return result
}

// DefaultVetAnalyzers matches golangci-lint's modern default vet suite.
var DefaultVetAnalyzers = append(analyzersExcept(vet.Suite, "loopclosure", "scannererr", "sqlrowserr"), inline.Analyzer)

func analyzersExcept(analyzers []*analysis.Analyzer, excludedNames ...string) []*analysis.Analyzer {
	var result []*analysis.Analyzer
	for _, analyzer := range analyzers {
		if !slices.Contains(excludedNames, analyzer.Name) {
			result = append(result, analyzer)
		}
	}
	return result
}
