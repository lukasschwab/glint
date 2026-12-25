// package golangci emulates behaviors from golangci-lint.
package golangci

import (
	"golang.org/x/tools/go/analysis"

	"github.com/gordonklaus/ineffassign/pkg/ineffassign"
	"github.com/kisielk/errcheck/errcheck"
	"github.com/lukasschwab/glint/pkg/golangci/govet"
	"github.com/lukasschwab/glint/pkg/golangci/unused"
	honnef "honnef.co/go/tools/analysis/lint"
	"honnef.co/go/tools/quickfix"
	gosimple "honnef.co/go/tools/simple"
	"honnef.co/go/tools/staticcheck"
	"honnef.co/go/tools/stylecheck"
)

// DefaultAnalyzers run by golangci-lint when no config is provided; see
// https://golangci-lint.run/usage/linters/#enabled-by-default
func DefaultAnalyzers() (result []*analysis.Analyzer) {
	// errcheck.Analyzer applies its version's default exclusions itself.
	result = append(result, errcheck.Analyzer)

	result = append(result, extractHonnefAnalyzers(gosimple.Analyzers)...)
	result = append(result, DefaultVetAnalyzers...)
	result = append(result, ineffassign.Analyzer)
	result = append(result, extractHonnefAnalyzers(staticcheck.Analyzers)...)
	result = append(result, defaultStyleAnalyzers()...)
	result = append(result, extractHonnefAnalyzers(quickfix.Analyzers)...)
	result = append(result, unused.Analyzer())

	return result
}

// DefaultVetAnalyzers matches golangci-lint's modern default vet suite.
// For vet alone, import pkg/golangci/govet directly to avoid linking the other presets.
var DefaultVetAnalyzers = govet.Analyzers()

var golangciDisabledStyleAnalyzers = map[string]struct{}{
	"ST1000": {},
	"ST1003": {},
	"ST1016": {},
	"ST1020": {},
	"ST1021": {},
	"ST1022": {},
}

func defaultStyleAnalyzers() []*analysis.Analyzer {
	var result []*analysis.Analyzer
	for _, analyzer := range stylecheck.Analyzers {
		if _, disabled := golangciDisabledStyleAnalyzers[analyzer.Analyzer.Name]; !disabled {
			result = append(result, analyzer.Analyzer)
		}
	}
	return result
}

func extractHonnefAnalyzers(pre []*honnef.Analyzer) []*analysis.Analyzer {
	extracted := make([]*analysis.Analyzer, len(pre))
	for i := range extracted {
		extracted[i] = pre[i].Analyzer
	}
	return extracted
}
