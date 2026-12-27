// Package nolintlint provides opt-in checking of glint nolint directives.
//
// Use individual analyzer names, not golangci-lint groups. For example,
// a format mismatch may trigger printf (govet) and SA5009 (staticcheck).
// With //nolint:printf,SA5009 each name must suppress its own finding.
package nolintlint

import (
	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis"
)

// Config configures directive validation. Unused named suppressions are
// diagnosed unless AllowUnused is set.
type Config = nolint.LintConfig

// Enable appends a nolintlint analyzer and enables shared suppression tracking
// on the given analyzers. It modifies the analyzers in place; call during
// linter setup, once per analyzer, before running them with glint.Main.
func Enable(analyzers []*analysis.Analyzer, cfg Config) []*analysis.Analyzer {
	return nolint.EnableLint(analyzers, cfg)
}
