package main

import (
	"log"
	"strings"

	"github.com/lukasschwab/glint/pkg/diagnostics"
	"github.com/lukasschwab/glint/pkg/golangci/forbidigo"
	"golang.org/x/tools/go/analysis"
)

func forbid(patterns ...string) *analysis.Analyzer {
	a, err := forbidigo.New(patterns)
	if err != nil {
		log.Fatal(err)
	}
	return a
}

// environmentRestrictions requires explicitly supplied configuration instead of
// ambient environment reads, which make code harder to test and can make
// analyzer results depend on inputs outside the Go analysis cache.
func environmentRestrictions() *analysis.Analyzer {
	return forbid(`p: '^os\.(Getenv|LookupEnv)$'
pkg: '^os$'
msg: inject configuration instead of reading the environment directly`)
}

// testRestrictions keeps tests in-process and avoids changing shared process
// state. Integration tests that genuinely require subprocesses may explicitly
// justify exceptions.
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
