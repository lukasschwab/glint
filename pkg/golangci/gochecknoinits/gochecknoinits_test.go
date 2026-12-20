package gochecknoinits

import (
	"embed"
	"testing"

	"github.com/lukasschwab/glint/internal/testfixture"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata
var fixtures embed.FS

func TestNew(t *testing.T) {
	analysistest.Run(t, testfixture.Dir(t, fixtures), New(), "gochecknoinits")
}
