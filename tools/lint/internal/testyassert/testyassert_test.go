package testyassert

import (
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestAnalyzer(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"p/p.go": `package p
import "testing"
func helper(t *testing.T, ok bool) {
	if !ok { t.Fatal("not ok") }
}`,
		"p/p_test.go": `package p
import std "testing"
type fake struct{}
func (fake) Error(string) {}
func probe(test *std.T, got, want int, ok bool, expired func() bool, setup func() error) {
	if got != want { test.Error("wrong result") } // want "use testy/check"
	if !ok { test.Errorf("got %d", got) } // want "use testy/check"
	if ok { test.Fatal("unexpected success") } // want "use testy/assert"
	if got < want { test.Fatalf("got %d", got) } // want "use testy/assert"
	if !ok { fake{}.Error("failed") }
	if !ok { test.Log("failed") }
	if expired() { test.Fatal("timeout") }
	if err := setup(); err != nil { test.Fatal(err) }
	test.Fatal("unreachable")
}`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, Analyzer, "p")
}
