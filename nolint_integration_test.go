package glint

import (
	_ "embed"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/peterldowns/testy/assert"
)

//go:embed internal/testcmd/nolintprobe/main.go
var nolintProbeSource string

func TestNolintLintBackend(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	writeTestFile(t, source, nolintProbeSource)
	binary := filepath.Join(dir, "nolintprobe")
	output, err := exec.Command("go", "build", "-buildvcs=false", "-o", binary, source).CombinedOutput()
	assertCommandSucceeded(t, err, string(output))

	module := newProbeModule(t, filepath.Join(dir, "target"), true)
	cache := filepath.Join(dir, "cache")
	file := filepath.Join(module, "dep", "dep.go")
	writeTestFile(t, file, `package dep
const Value = 1
func f(x int) { x = x } //nolint:assign,printf // intentional
`)
	clean := func(args ...string) {
		t.Helper()
		out, err := executeProbe(binary, module, cache, args...)
		assertCommandSucceeded(t, err, out)
		assert.Equal(t, "", out)
	}
	// No directive diagnostics from a fact-only dependency. When analyzed
	// directly, only the second name is stale, including on a cache hit.
	clean("./root")
	out := runProbe(t, binary, module, cache, "./dep")
	assertContains(t, "unused nolint directive for printf", out)
	assertNotContains(t, "unused nolint directive for assign", out)
	assertNotContains(t, "self-assignment", out)
	assert.Equal(t, out, runProbe(t, binary, module, cache, "./dep"))
	clean("-printf=false", "./dep")
	clean("-nolintlint=false", "./dep")
	// A single positive analyzer flag selects only that analyzer. Its
	// ordinary directive suppression must still work without the checker.
	clean("-assign", "./dep")

	writeTestFile(t, file, `package dep
const Value = 1
func f(x int) { x = x } //nolint:assign // intentional
`)
	clean("./dep")
	writeTestFile(t, file, `package dep
const Value = 1
func f(x int) { x = x }
`)
	assertContains(t, "self-assignment", runProbe(t, binary, module, cache, "./dep"))
	clean("-assign=false", "./dep")
}
