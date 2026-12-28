package forbidigo

import (
	_ "embed"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/forbidigo.go
var fixture string

func TestNew(t *testing.T) {
	t.Parallel()
	analyzer, err := New([]string{`p: '^fmt\.Println$'
msg: use structured logging`})
	assert.NoError(t, err)
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"forbidigo/forbidigo.go": fixture})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, analyzer, "forbidigo")
}
