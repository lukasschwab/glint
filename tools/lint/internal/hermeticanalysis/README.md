# hermeticanalysis

Analyzer results should depend only on inputs tracked by the Go analysis
cache. Read declared files through `pass.ReadFile` and supply configuration
when constructing the linter rather than discovering it during analysis.

| Check | Before | After |
| --- | --- | --- |
| Direct file read | `os.ReadFile(filename)` | `pass.ReadFile(filename)` for a declared input |
| Direct file open | `os.Open(filename)` | Read the declared input with `pass.ReadFile` |
| Ambient environment | `os.Environ()` | Capture explicit configuration in the linter |
| Directory discovery | `os.ReadDir(dir)` | Use `pass.Files` or `pass.OtherFiles` as appropriate |
| Glob | `filepath.Glob(pattern)` | Match against declared input filenames |
| Directory traversal | `filepath.Walk(dir, visit)` or `filepath.WalkDir(dir, visit)` | Iterate over declared inputs |

The analyzer checks direct calls in functions and methods bound to
`analysis.Analyzer.Run`. It does not follow helper calls, function variables,
or nested closures, and it provides no automatic fixes. The separate
repository-wide `forbidigo` policy covers `os.Getenv` and `os.LookupEnv`.
