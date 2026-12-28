// Package nolint filters diagnostics selected by source comments.
//
// Directives name individual analyzers, for example //nolint:printf for
// vet's printf check or //nolint:SA5009 for Staticcheck's format check.
package nolint

import (
	"slices"

	"github.com/lukasschwab/glint/pkg/diagnostics"
	"golang.org/x/tools/go/analysis"
)

// Wrap a.Run so directives filter only diagnostics reported by a. The analyzer
// still receives the original Pass, including every file, result, and fact.
func Wrap(a *analysis.Analyzer) {
	run := a.Run
	a.Run = func(pass *analysis.Pass) (any, error) {
		// Standalone callers can invoke Run without a prerequisite graph.
		// Keep the index and its filter local to this invocation.
		index := buildIndex(pass.Files, pass.Fset, false)
		local := analysis.Analyzer{Run: run}
		diagnostics.Filter(&local, func(_ *analysis.Pass, diag analysis.Diagnostic) bool {
			return !index.matches(diag.Pos, a.Name)
		})
		return local.Run(pass)
	}
}

// AttenuateAnalyzers wraps the supplied analyzers in place to honor nolint
// directives. Call once per analyzer, not in combination with Wrap.
func (d *Directives) AttenuateAnalyzers(roots []*analysis.Analyzer) {
	for _, a := range roots {
		a.Requires = append(slices.Clone(a.Requires), d.indexer)
		diagnostics.Filter(a, func(pass *analysis.Pass, diag analysis.Diagnostic) bool {
			return !d.index(pass).matches(diag.Pos, a.Name)
		})
	}
}
