package unparam

import (
	_ "embed"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/unparam.go
var unparamSource string

func TestNew(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"unparam/unparam.go": unparamSource,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, New(false), "unparam")
}
