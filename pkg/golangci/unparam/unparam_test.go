package unparam

import (
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestNew(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"unparam/unparam.go": `package unparam

func unparamUnused(a, b uint) uint { // want "unparamUnused - b is unused"
	a++
	return a
}
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, New(false), "unparam")
}
