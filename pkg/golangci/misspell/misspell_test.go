package misspell

import (
	_ "embed"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/spelling.go
var spelling string

//go:embed testdata/spelling.go.golden
var spellingGolden string

func TestNew(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"spelling/spelling.go":        spelling,
		"spelling/spelling.go.golden": spellingGolden,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.RunWithSuggestedFixes(t, dir, New(), "spelling")
}

func TestOptions(t *testing.T) {
	t.Parallel()
	analyzer, err := NewWithConfig(Config{
		Locale: "US", CommentsOnly: true,
		IgnoreRules: []string{"RECIEVE"},
		ExtraWords:  []Word{{Typo: "customm", Correction: "custom"}},
	})
	assert.NoError(t, err)
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"options/options.go": `package options

var message = "teh" // colour // want "col[o]ur is a misspelling of color"
// recieve is allowed.
// want +2 "cust[o]mm is a misspelling of custom"
/* A comment
with customm.
*/
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, analyzer, "options")
}

func TestInvalidOptions(t *testing.T) {
	t.Parallel()
	for _, cfg := range []Config{{Locale: "EU"}, {ExtraWords: []Word{{Typo: "!", Correction: "word"}}}} {
		if _, err := NewWithConfig(cfg); err == nil {
			t.Errorf("NewWithConfig(%+v) accepted invalid settings", cfg)
		}
	}
}
