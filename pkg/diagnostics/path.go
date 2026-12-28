package diagnostics

import (
	"regexp"

	"github.com/lukasschwab/glint/internal/source"
	"golang.org/x/tools/go/analysis"
)

// Path matches the filename of a diagnostic's primary position. Like nolint,
// it follows //line directives to Go files, but not to non-Go files.
// The filename may be absolute, relative, or rewritten by -trimpath.
// Avoid machine-specific paths: cached results can be reused across workspaces.
func Path(pattern *regexp.Regexp) Predicate {
	return func(pass *analysis.Pass, d analysis.Diagnostic) bool {
		if pass == nil || pass.Fset == nil || !d.Pos.IsValid() {
			return false
		}
		pos := source.Position(pass.Fset, d.Pos)
		return pos.IsValid() && pattern.MatchString(pos.Filename)
	}
}
