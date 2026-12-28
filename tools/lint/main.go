// Command lint runs Glint's own checks through go vet.
package main

import (
	"github.com/lukasschwab/glint"
	"github.com/lukasschwab/glint/pkg/golangci"
	"github.com/lukasschwab/glint/pkg/nolint"
	"github.com/lukasschwab/glint/tools/lint/internal/embeddedtestdata"
	"github.com/lukasschwab/glint/tools/lint/internal/hermeticanalysis"
	"github.com/lukasschwab/glint/tools/lint/internal/testyassert"
	"golang.org/x/tools/go/analysis/passes/modernize"
)

func main() {
	analyzers := append(golangci.DefaultAnalyzers(), modernize.Suite...)
	analyzers = append(analyzers, testRestrictions(), environmentRestrictions(), embeddedtestdata.Analyzer, hermeticanalysis.Analyzer, testyassert.Analyzer)
	glint.MainWithOptions(glint.Options{
		ValidateDirectives: &nolint.Validation{
			RequireSpecific:    true,
			RequireExplanation: true,
		},
	}, analyzers...)
}
