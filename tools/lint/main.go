// Command lint runs Glint's own checks through go vet.
package main

import (
	"log"
	"strings"

	"github.com/lukasschwab/glint"
	"github.com/lukasschwab/glint/pkg/diagnostics"
	"github.com/lukasschwab/glint/pkg/golangci"
	"github.com/lukasschwab/glint/pkg/golangci/forbidigo"
	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis"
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

func forbid(patterns ...string) *analysis.Analyzer {
	a, err := forbidigo.New(patterns)
	if err != nil {
		log.Fatal(err)
	}
	return a
}

func environmentRestrictions() *analysis.Analyzer {
	return forbid(`p: '^os\.(Getenv|LookupEnv)$'
pkg: '^os$'
msg: inject configuration instead of reading the environment directly`)
}

func testRestrictions() *analysis.Analyzer {
	a := forbid(
		`p: '^exec\.Command(Context)?$'
pkg: '^os/exec$'
msg: inject a command runner in unit tests`,
		`p: '^testing\.(T|B|F|TB)\.(Setenv|Chdir)$'
pkg: '^testing$'
msg: avoid changing process-wide state in tests`,
	)
	a.Name = "forbidigotest"
	diagnostics.Filter(a, func(pass *analysis.Pass, d analysis.Diagnostic) bool {
		return strings.HasSuffix(pass.Fset.PositionFor(d.Pos, false).Filename, "_test.go")
	})
	return a
}
