// Package vetx adapts analyzers for fact-only unitchecker runs.
package vetx

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Analyzers returns the analyzer roots to run for a unitchecker
// configuration. In VetxOnly mode only exported facts matter, so diagnostic
// roots run only the fact-producing analyzers reachable from them and keep
// their flags without running their own analysis. The input graph is left
// unchanged.
func Analyzers(analyzers []*analysis.Analyzer, args []string) []*analysis.Analyzer {
	config := ""
	for _, arg := range slices.Backward(args) {
		if !strings.HasPrefix(arg, "-") && strings.HasSuffix(arg, ".cfg") {
			config = arg
			break
		}
	}
	if config == "" {
		return analyzers
	}
	data, err := os.ReadFile(config)
	if err != nil {
		return analyzers
	}
	var cfg struct{ VetxOnly bool }
	if json.Unmarshal(data, &cfg) != nil || !cfg.VetxOnly {
		return analyzers
	}

	result := make([]*analysis.Analyzer, len(analyzers))
	for i, analyzer := range analyzers {
		if len(analyzer.FactTypes) > 0 {
			result[i] = analyzer
			continue
		}
		facts := factProducers(analyzer)
		if len(facts) == 0 {
			result[i] = analyzer
			continue
		}
		filtered := *analyzer
		filtered.Requires = facts
		filtered.Run = func(*analysis.Pass) (any, error) { return nil, nil }
		result[i] = &filtered
	}
	return result
}

// factProducers returns every fact-exporting analyzer reachable through a's
// requirements, preserving the full prerequisite graph of each producer.
func factProducers(a *analysis.Analyzer) []*analysis.Analyzer {
	var producers []*analysis.Analyzer
	seen := make(map[*analysis.Analyzer]bool)
	var visit func(*analysis.Analyzer)
	visit = func(a *analysis.Analyzer) {
		if seen[a] {
			return
		}
		seen[a] = true
		if len(a.FactTypes) > 0 {
			producers = append(producers, a)
		}
		for _, req := range a.Requires {
			visit(req)
		}
	}
	visit(a)
	return producers
}
