# embeddedtestdata

Embed analyzer fixtures so their contents, rather than checkout timestamps,
determine test-cache invalidation. Stage them with `analysistest.WriteFiles`.

| Check | Before | After |
| --- | --- | --- |
| Default fixture directory | `analysistest.TestData()` | Stage embedded fixtures with `analysistest.WriteFiles`. |
| Relative fixture directory | `analysistest.Run(t, "testdata", a, "p")` | `analysistest.Run(t, dir, a, "p")` |
| Joined relative fixture directory | `analysistest.RunWithSuggestedFixes(t, filepath.Join("testdata", "cases"), a, "p")` | `analysistest.RunWithSuggestedFixes(t, dir, a, "p")` |

For example, with `//go:embed testdata/p.go` on a package-level string `source`:

```go
dir, cleanup, err := analysistest.WriteFiles(map[string]string{"p/p.go": source})
assert.NoError(t, err)
t.Cleanup(cleanup)
analysistest.Run(t, dir, a, "p")
```

The analyzer reports direct `TestData` calls and constant relative paths
(including joins of constants) passed to either runner. It does not trace
variables or helper functions, check absolute paths, or provide automatic fixes.
