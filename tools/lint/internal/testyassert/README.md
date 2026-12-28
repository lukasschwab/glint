# testyassert

Glint’s own linter checks `_test.go` files for simple assertions. Use testy’s
`assert` for fatal failures and `check` for nonfatal ones.

| Check | Before | After | Suggested fix |
| --- | --- | --- | --- |
| Unexpected error | `if err != nil { t.Fatal(err) }` | `assert.NoError(t, err)` | Yes |
| Missing error | `if err == nil { t.Error("expected error") }` | `check.Error(t, err)` | No |
| Boolean variable | `if !ok { t.Fatal("expected true") }` | `assert.True(t, ok)` | No |
| Negated expectation | `if failed { t.Error("expected false") }` | `check.False(t, failed)` | No |
| Scalar comparison | `if got != want { t.Errorf("got %d, want %d", got, want) }` | `check.Equal(t, want, got)` | No |
| Error comparison in `True` or `False` | `check.False(t, err == nil)` | `check.Error(t, err)` | Yes |
| Scalar comparison in `True` or `False` | `assert.True(t, got != want)` | `assert.NotEqual(t, want, got)` | Yes |
| Length comparison | `check.True(t, len(xs) == 2)` | `check.Equal(t, 2, len(xs))` | No |
| Expected value first in `Equal` or `NotEqual` | `assert.Equal(t, actual, 2)` | `assert.Equal(t, 2, actual)` | Yes |

- Handwritten checks must be standalone `if` statements without an initializer
  or `else`, containing only a `*testing.T` call to `Fatal`, `Fatalf`, `Error`
  or `Errorf`. Only bare `Fatal(err)` and `Error(err)` get edits, with the same
  error variable and an existing, unshadowed testy import. Preserve useful
  failure context when converting other cases manually.
- Comparisons use `==` or `!=` on identical basic types, or an `error` variable
  on the left and `nil` on the right. Pointer identity and custom equality stay untouched.
- For testy calls, comparison edits require an unparenthesized comparison
  without internal comments. Scalar edits only swap `got` or `actual` with
  `want`, `expected` or a literal. Ordering checks skip calls with options.
  No edit removes comments.
