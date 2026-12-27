// Command nolintprobe exercises directive checking through glint's vet backend.
package main

import (
	"github.com/lukasschwab/glint"
	"github.com/lukasschwab/glint/pkg/nolintlint"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/assign"
	"golang.org/x/tools/go/analysis/passes/printf"
)

func main() {
	checks := []*analysis.Analyzer{assign.Analyzer, printf.Analyzer}
	glint.Main(nolintlint.Enable(checks, nolintlint.Config{
		RequireSpecific:    true,
		RequireExplanation: true,
	})...)
}
