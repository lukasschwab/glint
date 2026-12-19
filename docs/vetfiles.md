# Trying Go 1.28's `go.vet` experiment

If you want per-analyzer caching during `go test`, you can use Glint's
analyzer definitions without running the Glint CLI. This is an opt-in
experiment, not a requirement for `glint.Main`. The examples target Go
1.28rc1 and `golang.org/x/tools` v0.54.0, which aliases its analysis types
to the standard library's `go/analysis` on Go 1.28.

In the module being tested, expose your analyzers as a package variable
in an importable package, for example `internal/lint/suite.go`:

```go
package lint

import "github.com/lukasschwab/glint/pkg/golangci"

var Suite = golangci.DefaultAnalyzers()
```

Add a `go.vet` file in the module root, replacing `example.com/project`
with the module path:

```text
enable ./... example.com/project/internal/lint.Suite[errcheck]
```

```sh
GOEXPERIMENT=vetfiles go test ./...
```

The selector enables one member of the suite in addition to Go's own
checks. This uses the application's module graph, not a separate tools
module. It does not invoke `glint.Main` or apply Glint's `//nolint`
wrappers. Keep using the CLI for its output formats, fixes and directives.

Analyzer behavior can also differ between the drivers. For example, Go
1.28rc1's native driver skips AST object resolution, while the x/tools
unitchecker still provides it. `ineffassign` v0.2.0 relies on `ast.Ident.Obj`;
it can miss diagnostics in the native driver that the CLI would catch.
Validate an analyzer's results before adopting the native driver.

Go caches package types and individual analyzer passes. Changing a selector
in `go.vet` can reuse passes for analyzers that remain enabled. Editing the
Go package that declares `Suite` or changing its dependencies can invalidate
all its members. For independent invalidation, reference separate analyzer
packages directly where possible. The CLI uses `go vet -vettool`, which
still caches the tool's results as a unit; setting `GOEXPERIMENT` alone
does not change that.

See [the Go proposal](https://go.dev/issue/82464) for the evolving design.
