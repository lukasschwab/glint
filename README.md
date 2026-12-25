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
accepts any executable name. Point it at a built `glint` binary:

```json
{
    "go.lintTool": "glint",
    "go.lintFlags": ["-stdout", "."],
    "go.alternateTools": {
        "glint": "/absolute/path/to/glint"
    }
}
```

`go.lintFlags` needs the `.` package pattern: for package-scope linting the
extension runs the linter in the saved file's directory without adding a package
argument, and `glint` requires one. `go.lintOnSave` defaults to `package`, so
saving a file runs `glint -stdout .` for that package. The "Go: Lint Workspace"
command (or `"go.lintOnSave": "workspace"`) appends `./...`.

### GitHub Actions

Lint with `glint` in GitHub Actions: this repository ships an action that builds
and runs the glint module in a subdirectory of your choosing. For example, if
your repository defines a glint module in `tools/glint`:

```yaml
jobs:
  lint:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          persist-credentials: false
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          go-version-file: go.mod
          cache-dependency-path: |
            go.sum
            tools/glint/go.sum
      - name: Test local analyzers
        run: go -C tools/glint test -trimpath ./...
      - uses: lukasschwab/glint/action@c8137f519ffef35dc381aa56191380d9c8bcd7cd
        with:
          linter-directory: tools/glint
```

If the one-size-fits-all glint action doesn't suit your needs, use your own build
and lint steps. If the `actions/setup-go` cache proves finicky, consider
[`cloudx-io/setup-go`](https://github.com/cloudx-io/setup-go).
