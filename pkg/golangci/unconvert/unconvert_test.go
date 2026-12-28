package unconvert

import (
	"path/filepath"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestNew(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"conversions/conversions.go": `package conversions

//line logical.go:100:1
func redundant(i int) int       { return int(i) } // want "unnecessary conversion"
func necessary(i int) int64     { return int64(i) }
func rounded(f float64) float64 { return float64(f) }
func untyped() int              { return int(1) }
`})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	for _, result := range analysistest.Run(t, dir, New(), "conversions") {
		for _, diag := range result.Action.Diagnostics {
			pos := result.Pass.Fset.PositionFor(diag.Pos, false)
			assert.Equal(t, "conversions.go", filepath.Base(pos.Filename))
			assert.Equal(t, 4, pos.Line)
			assert.Equal(t, 45, pos.Column)
		}
	}
}

func TestFastMath(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"fastmath/fastmath.go": `package fastmath
func rounded(f float64) float64 { return float64(f) } // want "unnecessary conversion"
func necessary(i int) int64     { return int64(i) }
`})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, NewWithConfig(Config{FastMath: true}), "fastmath")
}
