// Package source resolves Go source locations for diagnostic suppression.
package source

import (
	"go/token"
	"strings"
)

// Position follows //line directives that point to Go files. For other
// targets, such as templates, use the location in the Go input instead.
func Position(fset *token.FileSet, pos token.Pos) token.Position {
	location := fset.Position(pos)
	if strings.HasSuffix(location.Filename, ".go") {
		return location
	}
	return fset.PositionFor(pos, false)
}
