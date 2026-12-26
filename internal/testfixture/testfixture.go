// Package testfixture stages embedded analyzer inputs outside the checkout.
package testfixture

import (
	"embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/peterldowns/testy/assert"
)

// Dir returns a real testdata tree for analysistest and its go subprocesses.
func Dir(t *testing.T, files embed.FS) string {
	t.Helper()
	dir := t.TempDir()
	assert.NoError(t, os.CopyFS(dir, files))
	return filepath.Join(dir, "testdata")
}
