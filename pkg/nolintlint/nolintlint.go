// Package nolintlint provides opt-in checking of glint nolint directives.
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
