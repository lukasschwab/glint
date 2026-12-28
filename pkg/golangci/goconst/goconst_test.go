package goconst

import (
	_ "embed"
	"path/filepath"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/a.go
var a string

//go:embed testdata/b.go
var b string

func TestNew(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"repeats/a.go": a, "repeats/b.go": b})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	columns := map[string]int{"a.go": 31, "b.go": 32}
	for _, result := range analysistest.Run(t, dir, New(), "repeats") {
		for _, diag := range result.Action.Diagnostics {
			pos := result.Pass.Fset.PositionFor(diag.Pos, false)
			assert.Equal(t, columns[filepath.Base(pos.Filename)], pos.Column)
		}
	}
}

//go:embed testdata/options.go
var options string

//go:embed testdata/options_test.go
var optionsTest string

func TestOptions(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{"options/options.go": options, "options/options_test.go": optionsTest})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	config := DefaultConfig()
	config.MinOccurrences = 2
	config.IgnoreStrings = []string{"^ignored$"}
	config.IgnoreTests = true
	config.FindDuplicates = true
	analyzer := NewWithConfig(config)
	// Configuration is snapshotted at construction.
	config.IgnoreStrings[0] = "^repeat$"
	analysistest.Run(t, dir, analyzer, "options")
}
