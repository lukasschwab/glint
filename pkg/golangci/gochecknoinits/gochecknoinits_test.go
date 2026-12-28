package gochecknoinits

import (
	_ "embed"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/gochecknoinits.go
var fixture string

func TestNew(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"gochecknoinits/gochecknoinits.go": fixture})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, New(), "gochecknoinits")
}
