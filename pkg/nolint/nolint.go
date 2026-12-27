// Package nolint filters diagnostics selected by source comments.
//
// Directives name individual analyzers, for example //nolint:printf for
// vet's printf check or //nolint:SA5009 for Staticcheck's format check.
package nolint

import (
	"slices"

	"golang.org/x/tools/go/analysis"
)

// Wrap a.Run so directives filter only diagnostics reported by a. The analyzer
// still receives the original Pass, including every file, result, and fact.
func Wrap(a *analysis.Analyzer) {
	wrap(a, func(pass *analysis.Pass) *directiveIndex {
		return buildIndex(pass.Files, pass.Fset, false)
	})
}

// AttenuateAnalyzers wraps the supplied analyzers in place to honor nolint
// directives. Call once per analyzer, not in combination with Wrap.
func (d *Directives) AttenuateAnalyzers(roots []*analysis.Analyzer) {
	for _, a := range roots {
		a.Requires = append(slices.Clone(a.Requires), d.indexer)
		wrap(a, d.index)
	}
}

func wrap(a *analysis.Analyzer, indexFor func(*analysis.Pass) *directiveIndex) {
	run := a.Run
	a.Run = func(pass *analysis.Pass) (any, error) {
		index := indexFor(pass)
		report := pass.Report
		pass.Report = func(d analysis.Diagnostic) {
			if !index.matches(d.Pos, a.Name) {
				report(d)
			}
		}
		defer func() { pass.Report = report }()
		return run(pass)
	}
}
