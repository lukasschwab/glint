# testyassert

Glint’s own linter flags handwritten assertions in `_test.go` files. Use
testy’s `check` to continue after a failure and `assert` to stop the test.

| Rule | Before | After |
| --- | --- | --- |
| Nonfatal (`Error`) | `if !ok { t.Error("expected success") }` | `check.True(t, ok)` |
| Nonfatal (`Errorf`) | `if got != want { t.Errorf("got %d, want %d", got, want) }` | `check.Equal(t, want, got)` |
| Fatal (`Fatal`) | `if err != nil { t.Fatal(err) }` | `assert.NoError(t, err)` |
| Fatal (`Fatalf`) | `if n != 1 { t.Fatalf("got %d, want 1", n) }` | `assert.Equal(t, 1, n)` |

The `if` must have no initializer or `else`, and its body must contain only
the failure call on a `*testing.T`. The condition must be an identifier or a
unary or binary expression. Unconditional failures, bare predicate calls
like `if expired()`, and setup guards like `if err := setup(); err != nil`
are left alone.

There’s no autofix. Choose the helper manually and preserve useful failure
context. The analyzer doesn’t inspect existing testy calls.
