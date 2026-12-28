package a

import (
	"testing"

	must "github.com/peterldowns/testy/assert"
	"github.com/peterldowns/testy/check"
)

type failure struct{}

func (*failure) Error() string { return "failed" }

func calls(t *testing.T, err error, ptr *failure, a, b *int, x, y number, names []string) {
	must.True(t, err == nil)         // want "use must.NoError"
	if !check.False(t, err == nil) { // want "use check.Error"
		t.Log("missing error")
	}
	must.False(t, err /* context */ != nil) // want "use must.NoError"
	check.True(t, len(names) == 1)          // want "use check.Equal"
	must.False(t, names[0] == "")           // want "use must.NotEqual"
	must.True(t, ptr == nil)
	must.True(t, a == b)
	must.False(t, x != y)
	must.True(t, err == nil && ptr == nil)
}

func order(t *testing.T, got, want int, next func() int) {
	must.True(t, got == want) // want "use must.Equal"
	must.Equal(t, got, 1)     // want "expected value before"
	must.Equal(t, got, want)  // want "expected value before"
	must.Equal(t, want, got)
	must.Equal(t, next(), want)
}
