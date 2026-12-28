package testyassert

import (
	"embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata
var fixtures embed.FS

func TestAnalyzer(t *testing.T) {
	dir := t.TempDir()
	assert.NoError(t, os.CopyFS(dir, fixtures))
	analysistest.RunWithSuggestedFixes(t, filepath.Join(dir, "testdata"), Analyzer, "a")
}
