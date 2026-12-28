// Command lint runs Glint's own checks through go vet.
package main

import (
	"github.com/lukasschwab/glint"
	"github.com/lukasschwab/glint/pkg/golangci"
	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis/passes/modernize"
)

func main() {
	analyzers := append(golangci.DefaultAnalyzers(), modernize.Suite...)
	analyzers = append(analyzers, testRestrictions(), environmentRestrictions())
	glint.MainWithOptions(glint.Options{
		ValidateDirectives: &nolint.Validation{
			RequireSpecific:    true,
			RequireExplanation: true,
		},
	}, analyzers...)
}
