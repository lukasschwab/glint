// Package nolint filters diagnostics selected by source comments.
//
// Directives name individual analyzers, for example //nolint:printf for
// vet's printf check or //nolint:SA5009 for Staticcheck's format check.
package nolint

import (
	"go/token"
	"slices"
	"sync/atomic"

	"github.com/lukasschwab/glint/pkg/diagnostics"
	"golang.org/x/tools/go/analysis"
)

// UsageRecorder returns a function that credits a directive consumed by the
// analyzer itself, without a diagnostic. Pass the exact comment position;
// other names and enclosing directives are not credited. It returns nil if
// there is no usage to track for this pass.
func UsageRecorder(pass *analysis.Pass) func(token.Pos) {
	for _, result := range pass.ResultOf {
		index, ok := result.(*directiveIndex)
		if !ok {
			continue
		}
		usage := make(map[token.Pos]*atomic.Bool)
		for _, file := range index.files {
			for _, d := range file.directives {
				if used := d.used[pass.Analyzer.Name]; used != nil {
					usage[d.pos] = used
				}
			}
		}
		if len(usage) == 0 {
			return nil
		}
		return func(pos token.Pos) {
			if used := usage[pos]; used != nil {
				used.Store(true)
			}
		}
	}
	return nil
}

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
