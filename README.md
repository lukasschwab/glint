# glint

Experimental Go-defined metalinter.

> [!NOTE]
> Glint supports Go 1.26.9+ on the 1.26 release line, or Go 1.27.2 and newer.
> This also applies to the `go` command used to run vet ([Go issue #81757](https://go.dev/issue/81757)).

Glint runs ordinary [`analysis.Analyzer`](https://pkg.go.dev/golang.org/x/tools/go/analysis)
values through `go vet`, so analyzer results participate in the Go build cache.
Add a small Go program to your project:

```go
package main

import (
	"github.com/lukasschwab/glint"
	"github.com/lukasschwab/glint/pkg/golangci"
)

func main() {
	glint.Main(golangci.DefaultAnalyzers()...)
}
```

Add, remove, and configure analyzers in Go. See [GitHub Actions](docs/github-actions.md)
for an isolated tools module and cache-aware CI setup.

### `-fix`

`glint` can apply analyzer-produced autofixes.

```console
$ go run ./cmd/glint -fix -diff ./pkg/nolint/testdata # Show changes
--- ./pkg/nolint/testdata/c.go (old)
+++ ./pkg/nolint/testdata/c.go (new)
@@ -5,8 +5,7 @@
 // Should trigger some gosimple fix.
 func example() {
        // Simplifiable code
-       var x int
-       x = 0
+       var x int = 0
        fmt.Println(x)
 
        // Simplifiable loop
$ go run ./cmd/glint -fix ./pkg/nolint/testdata # Apply changes
```

### `nolint` directives

`nolint` directives suppress diagnostics from named analyzers. They filter
reported diagnostics (and therefore their suggested fixes) after the analyzer
has run: files remain analyzer inputs, and results and facts are preserved.
They do not avoid analyzer work or fact production.

The grammar is `//nolint:analyzer[, analyzer...] [// explanation]`.
Whitespace around analyzer names is accepted. A name must exactly match an
analyzer; unknown or malformed names are silent no-ops for now.

Ordinary GolangCI-compatible directives infer scope from their placement. A
directive starts with the physical lines occupied by its comment group. A
leading comment group also covers an AST node when the group ends immediately
before the node and both start in the same column. Consequently:

- A directive after source code covers only that physical line.
- A directive before a function, declaration, or statement covers that node's
  token range, including nested code.
- A directive before a standalone `{ ... }` block covers that block.
- A directive immediately before the `package` clause covers the file.
- A blank line or different indentation prevents attachment. The directive
  then covers only its own comment lines, which usually suppresses nothing.

Any matching line or node range suppresses the diagnostic. Directives never
apply to another analyzer. Diagnostics without a valid primary position are
never suppressed, because Glint cannot reliably associate them with source
text.

You shouldn't be using them anyway.

For example, exempt a file from `nilinterface` linting:

```go
//nolint:nilinterface
package main

func example() {
	ignoreErr() //nolint:errcheck
}

//nolint:nilinterface // third-party interface contract
func compatible(value any) {
	_ = consume(value)
}

func lookup(m map[string]*int, key string) {
	//nolint:nilness // contain this exceptional flow
	{
		value, ok := m[key]
		if ok {
			consume(value)
		}
	}
}
```

### `vscode-go`

VS Code's [`vscode-go` extension](https://github.com/golang/vscode-go) offers a
fixed list of lint tools in its settings UI, but the `go.lintTool` setting
accepts any executable name. Point it at a built `glint` binary and pass
`-stdout`:

```json
{
    "go.lintTool": "glint",
    "go.lintFlags": ["-stdout"]
}
```

`go.lintOnSave` defaults to `package`: saving a file runs `glint -stdout` in the
saved file's directory and reports diagnostics for that package. The "Go: Lint
Workspace" command (or `"go.lintOnSave": "workspace"`) appends `./...` for a
workspace-wide check. Don't put `./...` or `-fix` in `go.lintFlags`: scope
belongs to the extension, and fixes should stay an explicit action.

The extension finds `glint` through `go.alternateTools`, `GOBIN`, `GOPATH/bin`,
or `PATH`. To use a locally built binary without installing it:

```json
{
    "go.alternateTools": {
        "glint": "/absolute/path/to/glint"
    }
}
```

`glint` isn't one of the extension's named lint tools, so the settings UI may
flag the value; the extension still runs it. When a new lint starts, the
extension cancels the previous one, kills its process tree, and discards the
superseded results. Glint terminates promptly on `SIGINT` and `SIGTERM`, so a
cancelled run neither lingers nor publishes stale diagnostics.

If you open the Go VS Code output, saving a file should trigger a `glint` run and
print the findings. For example:

```log
2025-03-05 19:26:58.484 [info] Linting...
2025-03-05 19:26:58.485 [info] Starting linting the current package at /Users/lukas/Programming/temp/fiber/middleware/etag
2025-03-05 19:27:04.989 [info] /Users/lukas/Programming/temp/fiber/middleware/etag>Finished running tool: /Users/lukas/Programming/glint/glint -stdout
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag.go:57:12 unchecked error
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag.go:61:15 unchecked error
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag.go:69:15 unchecked error
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag.go:71:15 unchecked error
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag_test.go:24:66 nil passed to interface parameter
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag_test.go:40:66 nil passed to interface parameter
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag_test.go:56:66 nil passed to interface parameter
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag_test.go:72:66 nil passed to interface parameter
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag_test.go:105:51 nil passed to interface parameter
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag_test.go:159:51 nil passed to interface parameter
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag_test.go:217:51 nil passed to interface parameter
2025-03-05 19:27:04.990 [info] /Users/lukas/Programming/temp/fiber/middleware/etag/etag_test.go:258:51 nil passed to interface parameter
```
