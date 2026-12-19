// Package testfixture stages embedded analyzer inputs outside the checkout.
package testfixture

import (
	"embed"
	"os"
	"path/filepath"
	"testing"
)

// Dir returns a real testdata tree for analysistest and its go subprocesses.
func Dir(t *testing.T, files embed.FS) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, files); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "testdata")
}
