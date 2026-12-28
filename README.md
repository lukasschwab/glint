# ![](./static/glimmer-adaptive.svg) glint [![Go Reference](https://pkg.go.dev/badge/github.com/lukasschwab/glint.svg)](https://pkg.go.dev/github.com/lukasschwab/glint)

`glint` is a Go-defined metalinter. It aims to be *fast, unopinionated, and
agent-friendly.* To use it, add a small Go submodule that compiles the
analyzers you want into a standalone binary. [Read the announcement and
benchmarks.](https://lukasschwab.me/glint/)

<details><summary>Use <code>glint</code> as a drop-in replacement for <code>golangci-lint</code>...</summary>

```go
package main

import (
	"github.com/lukasschwab/glint"
	"github.com/lukasschwab/glint/pkg/golangci"
)

func main() {
	// Add any analyzers you like. This set reflects golangci-lint defaults.
	glint.Main(golangci.DefaultAnalyzers()...)
}
```

</details>

Add, remove, and configure analyzers in Go instead of YAML. See
[action/README.md](action/README.md) for an  isolated tools module and
cache-aware CI setup, or check out another project's [migration to
`glint`](https://github.com/lukasschwab/tiir/commit/23d663332b1a7ae2ba5d7531fff6a662606a585d).

## Getting started

Most projects use `glint` as a tool submodule in `./tools/lint` and build
reusable binaries from that submodule as necessary. Examples:

- `glint` is linted with `glint`. [./tools/lint](./tools/lint) uses
  golangci-lint's default analyzers, adds common third-party analyzers like
  `modernize`, and implements several custom analyzers bespoke to this project.
- A typical migration to `glint` might look like
  https://github.com/lukasschwab/tiir/commit/23d663332b1a7ae2ba5d7531fff6a662606a585d:
  create the submodule, configure `glint.Main`, and add niceties (here, a
  Makefile and a GitHub Actions step).

If you work with coding agents, I'd recommend using them to assess the
migration. Agents are also useful for creating and tuning custom lint rules ---
this is modular, disposable code.

<details><summary>Ask your coding agent if <code>glint</code> is right for your project...</summary>

```markdown
Migrate the linter config in this Go project to github.com/lukasschwab/glint and
assess its value for our local development and CI:

- Resolve discrepancies you find. Use filter rules and introduce custom
  analyzers as necessary. glint/pkg/golangci provides compatibility helpers for
  golangci-lint.

- Benchmark glint against my prior linter. Lint several times to measure
  performance with a warm cache, interleave changes to linted files, and explain
  glint's impact on timing for routine dev and deployment.

- Skim the project git history for fixes that could have been caught by a
  narrowly-tailored lint rule. Skim its agent guidelines (e.g. AGENTS.md) for
  code style instructions and prohibitions. Propose up to three strong
  candidates and explain how you would incorporate the analyzers into glint.
```

</details>

Note: `glint` supports Go 1.26.9+ on the 1.26 release line, or Go 1.27.2 and
newer. See [Go issue #81757](https://go.dev/issue/81757).

## Guides

### Lint in GitHub Actions

Lint with `glint` in GitHub Actions: this repository ships an action that builds
and runs the glint module in a subdirectory of your choosing. For example, if
your repository defines a glint module in `tools/lint`:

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
            tools/lint/go.sum
      - name: Test local analyzers
        run: go -C tools/lint test -trimpath ./...
      - uses: lukasschwab/glint/action@<commit hash>
        with:
          linter-directory: tools/lint
```

If the one-size-fits-all glint action doesn't suit your needs, use your own build
and lint steps. This repository uses
[`cloudx-io/setup-go`](https://github.com/cloudx-io/setup-go) to keep its test
and lint caches separate.

### Auto-fix with `-fix`

`glint` can apply analyzer-produced autofixes.

```console
$ go run ./tools/lint -fix -diff ./pkg/nolint/testdata # Show changes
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
$ go run ./tools/lint -fix ./pkg/nolint/testdata # Apply changes
```

### Ignore diagnostics with `nolint` 

`nolint` directives suppress diagnostics from named analyzers. They filter
reported diagnostics (and therefore their suggested fixes) after the analyzer
runs. They do not avoid analyzer work or fact production.

`glint`'s nolint grammar is `//nolint:analyzer[, analyzer...] [// explanation]`.
Use the exact, case-sensitive name of each analyzer reporting a finding.
`glint` ignores whitespace around names. For example:

| Linter | Finding | glint directive |
|:--- |:--- |:--- |
| `govet` | Format argument mismatch | `//nolint:printf` |
| `staticcheck` | Format argument mismatch | `//nolint:SA5009` |
| `unused` | Unused declaration | `//nolint:U1000` |

Directives stack: `//nolint:printf,SA5009` suppresses *both* `printf` and
`SA5009`.

- A directive on the same line as source code covers only that line.
- A directive before a function, declaration, or statement covers that node's
  token range, including nested code.
- A directive before a standalone `{ ... }` block covers that block.
- A directive immediately before the `package` clause covers the file.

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

To diagnose unused or unjustified `nolint` directives — analogous to
`nolintlint` — provide the `ValidateDirectives` option where you construct
`glint`:

```go
// Import "github.com/lukasschwab/glint/pkg/nolint".
glint.MainWithOptions(glint.Options{
	ValidateDirectives: &nolint.Validation{
		RequireSpecific:    true,
		RequireExplanation: true,
	},
}, golangci.DefaultAnalyzers()...)
```

### Lint with `vscode-go`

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
