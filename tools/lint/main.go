// Command lint runs Glint's own checks through go vet.
package main

import (
	"github.com/lukasschwab/glint"
	"github.com/lukasschwab/glint/pkg/golangci"
	"golang.org/x/tools/go/analysis/passes/modernize"
)

func main() {
	analyzers := append(golangci.DefaultAnalyzers(), modernize.Suite...)
	glint.Main(analyzers...)
}
