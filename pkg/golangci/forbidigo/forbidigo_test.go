package forbidigo

import (
	"embed"
	"testing"

	"github.com/lukasschwab/glint/internal/testfixture"
	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata
var fixtures embed.FS

func TestNew(t *testing.T) {
	analyzer, err := New([]string{`p: '^fmt\.Println$'
msg: use structured logging`})
	assert.NoError(t, err)
	analysistest.Run(t, testfixture.Dir(t, fixtures), analyzer, "forbidigo")
}
