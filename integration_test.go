package glint

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/peterldowns/testy/assert"
	"github.com/peterldowns/testy/check"
)

// Embed the probe so edits invalidate the test result even though a subprocess builds it.
//
//go:embed internal/testcmd/cacheprobe/main.go
var cacheProbeSource string

func TestCachedBackendCorrectness(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}

	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	writeTestFile(t, source, cacheProbeSource)
	binary := filepath.Join(dir, "cacheprobe")
	// Reuse the build cache for the tool, but isolate each scenario below.
	command := exec.Command("go", "build", "-buildvcs=false", "-o", binary, source)
	output, err := command.CombinedOutput()
	assertCommandSucceeded(t, err, string(output))

	t.Run("warns about an affected vet toolchain", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("uses a Unix shell to emulate the Go command")
		}
		goCommand, err := exec.LookPath("go")
		assert.NoError(t, err)
		wrapperDir := t.TempDir()
		wrapper := filepath.Join(wrapperDir, "go")
		writeTestFile(t, wrapper, `#!/bin/sh
if [ "$1" = env ] && [ "$2" = GOVERSION ]; then
    echo go1.27.1
else
    exec "$GLINT_TEST_GO" "$@"
fi
`)
		assert.NoError(t, os.Chmod(wrapper, 0o755))
		t.Setenv("GLINT_TEST_GO", goCommand)
		t.Setenv("PATH", wrapperDir+string(os.PathListSeparator)+os.Getenv("PATH"))

		module := newProbeModule(t, filepath.Join(t.TempDir(), "target"), false)
		command := exec.Command(binary, "-json", "./dep")
		command.Dir = module
		command.Env = environmentWith(os.Environ(), "GOCACHE", t.TempDir())
		var stderr bytes.Buffer
		command.Stderr = &stderr
		output, err := command.Output()
		assertCommandSucceeded(t, err, stderr.String())
		assertContains(t, "go1.27.1: This version of Go has a known vet cache correctness bug", stderr.String())
		assertContains(t, "cache probe for example.com/target/dep", string(output))
		assertNotContains(t, "known vet cache correctness bug", string(output))
	})

	t.Run("dependency result cannot poison later root", func(t *testing.T) {
		module := newProbeModule(t, filepath.Join(t.TempDir(), "target"), true)
		cache := t.TempDir()

		rootOutput := runProbe(t, binary, module, cache, "./root")
		assertContains(t, "cache probe for example.com/target/root", rootOutput)
		depOutput := runProbe(t, binary, module, cache, "./dep")
		assertContains(t, "cache probe for example.com/target/dep", depOutput)
		warmOutput := runProbe(t, binary, module, cache, "./dep")
		assert.Equal(t, depOutput, warmOutput)
		// The reverse transition must not replay diagnostic output from
		// a package that is now only a dependency.
		assertNotContains(t, "cache probe for example.com/target/dep", rootOutput)
		reverseCache := t.TempDir()
		runProbe(t, binary, module, reverseCache, "./dep")
		reverseOutput := runProbe(t, binary, module, reverseCache, "./root")
		assertNotContains(t, "cache probe for example.com/target/dep", reverseOutput)
	})

	t.Run("reuse diagnostic roots across target sets", func(t *testing.T) {
		module := newProbeModule(t, filepath.Join(t.TempDir(), "target"), true)
		cache := t.TempDir()
		trace := t.TempDir()
		t.Setenv("CACHEPROBE_TRACE", trace)

		runProbe(t, binary, module, cache, "./dep")
		marker := filepath.Join(trace, base64.RawURLEncoding.EncodeToString([]byte("example.com/target/dep")))
		assert.NoError(t, os.Remove(marker))
		result := runProbe(t, binary, module, cache, "./...")
		assertContains(t, "cache probe for example.com/target/dep", result)
		assertContains(t, "cache probe for example.com/target/root", result)
		assertContains(t, "dependency fact from example.com/target/dep", result)
		_, err := os.Stat(marker)
		assert.True(t, os.IsNotExist(err))
	})

	t.Run("relative targets include their semantic working directory", func(t *testing.T) {
		module := newProbeModule(t, filepath.Join(t.TempDir(), "target"), true)
		cache := t.TempDir()

		rootOutput := runProbe(t, binary, filepath.Join(module, "root"), cache, "./...")
		assertContains(t, "cache probe for example.com/target/root", rootOutput)
		moduleOutput := runProbe(t, binary, module, cache, "./...")
		assertContains(t, "cache probe for example.com/target/dep", moduleOutput)
	})

	t.Run("shared cache preserves paths between worktrees", func(t *testing.T) {
		base := t.TempDir()
		first := newProbeModule(t, filepath.Join(base, "first"), false)
		second := newProbeModule(t, filepath.Join(base, "second"), false)
		cache := t.TempDir()

		firstOutput := runProbe(t, binary, first, cache, "./...")
		secondOutput := runProbe(t, binary, second, cache, "./...")
		assertContains(t, filepath.Join(first, "dep", "dep.go"), firstOutput)
		assertContains(t, filepath.Join(second, "dep", "dep.go"), secondOutput)
		assertNotContains(t, first, secondOutput)
	})

	t.Run("imported positions from cached exports stay in current worktree", func(t *testing.T) {
		base := t.TempDir()
		first := newProbeModule(t, filepath.Join(base, "first"), true)
		second := newProbeModule(t, filepath.Join(base, "second"), true)
		cache := t.TempDir()
		// The dependency is unchanged but the root must be analyzed again.
		// Rebasing cached JSON alone cannot repair a stale imported object's
		// position when it is used in a *new* diagnostic.
		writeTestFile(t, filepath.Join(second, "root", "root.go"), "package root\n\nimport \"example.com/target/dep\"\n\nconst Value = dep.Value + 1\n")
		for _, directory := range []string{first, second} {
			output := runProbe(t, binary, directory, cache, "./...")
			related := filepath.Join(directory, "dep", "dep.go") + ":3:7: \tdependency fact from example.com/target/dep"
			assertContains(t, related, output)
			if directory == second {
				assertNotContains(t, first, output)
			}
		}
	})

	t.Run("workspace exports stay in current worktree", func(t *testing.T) {
		base := t.TempDir()
		cache := t.TempDir()
		first := filepath.Join(base, "first")
		second := filepath.Join(base, "second")
		for _, directory := range []string{first, second} {
			for _, module := range []string{"dep", "root"} {
				path := filepath.Join(directory, module)
				assert.NoError(t, os.MkdirAll(path, 0o755))
				writeTestFile(t, filepath.Join(path, "go.mod"), "module example.com/work/"+module+"\n\ngo 1.26.0\n")
			}
			writeTestFile(t, filepath.Join(directory, "go.work"), "go 1.26.0\n\nuse (\n\t./dep\n\t./root\n)\n")
			writeTestFile(t, filepath.Join(directory, "dep", "dep.go"), "package dep\n\nconst Value = 1\n")
			rootSource := "package root\n\nimport \"example.com/work/dep\"\n\nconst Value = dep.Value"
			if directory == second {
				rootSource += " + 1"
			}
			writeTestFile(t, filepath.Join(directory, "root", "root.go"), rootSource+"\n")
			output := runProbe(t, binary, directory, cache, "./dep/...", "./root/...")
			related := filepath.Join(directory, "dep", "dep.go") + ":3:7: \tdependency fact from example.com/work/dep"
			assertContains(t, related, output)
			if directory == second {
				assertNotContains(t, first, output)
			}
		}
	})

	t.Run("applying fixes is scoped to each worktree", func(t *testing.T) {
		base := t.TempDir()
		first := newProbeModule(t, filepath.Join(base, "first"), false)
		second := newProbeModule(t, filepath.Join(base, "second"), false)
		cache := t.TempDir()

		const edited = "package dep\n\nconst Value = 99\n"
		firstFile := filepath.Join(first, "dep", "dep.go")
		for _, directory := range []string{first, second} {
			output, err := executeProbe(binary, directory, cache, "-trimpath", "-fix", "./dep")
			assertCommandSucceeded(t, err, output)
			content, err := os.ReadFile(filepath.Join(directory, "dep", "dep.go"))
			assert.NoError(t, err)
			assertContains(t, "const Value = 2", string(content))
			if directory == first {
				writeTestFile(t, firstFile, edited)
			}
		}
		content, err := os.ReadFile(firstFile)
		assert.NoError(t, err)
		assert.Equal(t, edited, string(content))
	})
}

func assertContains(t *testing.T, want, got string) {
	t.Helper()
	if !check.True(t, strings.Contains(got, want)) {
		t.Logf("missing %q in:\n%s", want, got)
		t.FailNow()
	}
}

func assertNotContains(t *testing.T, unwanted, got string) {
	t.Helper()
	if !check.False(t, strings.Contains(got, unwanted)) {
		t.Logf("unexpected %q in:\n%s", unwanted, got)
		t.FailNow()
	}
}

func assertCommandSucceeded(t *testing.T, err error, output string) {
	t.Helper()
	if !check.NoError(t, err) {
		t.Logf("command failed: %v\n%s", err, output)
		t.FailNow()
	}
}

func newProbeModule(t *testing.T, directory string, withRoot bool) string {
	t.Helper()
	assert.NoError(t, os.MkdirAll(filepath.Join(directory, "dep"), 0o755))
	writeTestFile(t, filepath.Join(directory, "go.mod"), "module example.com/target\n\ngo 1.25.0\n")
	writeTestFile(t, filepath.Join(directory, "dep", "dep.go"), "package dep\n\nconst Value = 1\n")
	if withRoot {
		assert.NoError(t, os.MkdirAll(filepath.Join(directory, "root"), 0o755))
		writeTestFile(t, filepath.Join(directory, "root", "root.go"), "package root\n\nimport \"example.com/target/dep\"\n\nconst Value = dep.Value\n")
	}
	return directory
}

func writeTestFile(t *testing.T, filename, content string) {
	t.Helper()
	assert.NoError(t, os.WriteFile(filename, []byte(content), 0o644))
}

func runProbe(t *testing.T, binary, directory, cache string, patterns ...string) string {
	t.Helper()
	output, err := executeProbe(binary, directory, cache, patterns...)
	if !check.True(t, isDiagnosticExit(err)) {
		t.Logf("run cacheprobe: expected exit code 3, got %v\n%s", err, output)
		t.FailNow()
	}
	return output
}

func executeProbe(binary, directory, cache string, patterns ...string) (string, error) {
	args := append([]string{"-stdout"}, patterns...)
	command := exec.Command(binary, args...)
	command.Dir = directory
	command.Env = environmentWith(os.Environ(), "GOCACHE", cache)
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	err := command.Run()
	return output.String(), err
}

func isDiagnosticExit(err error) bool {
	var exitError *exec.ExitError
	return errors.As(err, &exitError) && exitError.ExitCode() == 3
}

func environmentWith(environment []string, name, value string) []string {
	prefix := name + "="
	result := make([]string, 0, len(environment)+1)
	for _, item := range environment {
		if !strings.HasPrefix(item, prefix) {
			result = append(result, item)
		}
	}
	return append(result, prefix+value)
}

func TestCancellationTerminatesSubprocessTree(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}
	if runtime.GOOS == "windows" {
		t.Skip("process-group termination is Unix-specific")
	}

	binary := buildCancelTool(t)
	cache := t.TempDir()
	module := newCancelModule(t)

	// Reuse one module and cache across repeated launch/cancel cycles, as an
	// editor session would.
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		for cycle := range 3 {
			t.Run(fmt.Sprintf("%s/cycle%d", sig, cycle), func(t *testing.T) {
				stdout, stderr := cancelRun(t, binary, module, cache, sig)
				assert.Equal(t, "", stdout)
				assert.Equal(t, "", stderr)
			})
		}
	}
}

func TestRunsAfterCancellationStillReport(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}
	if runtime.GOOS == "windows" {
		t.Skip("process-group termination is Unix-specific")
	}

	binary := buildCancelTool(t)
	cache := t.TempDir()
	module := newCancelModule(t)

	cancelRun(t, binary, module, cache, syscall.SIGTERM)

	command := exec.Command(binary, "-stdout", "./fast", "./slow")
	command.Dir = module
	command.Env = environmentWith(os.Environ(), "GOCACHE", cache)
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	if !check.Equal(t, 3, exitCode(t, command.Run())) {
		t.Logf("stdout:\n%s\nstderr:\n%s", stdout.String(), stderr.String())
		t.FailNow()
	}
	for _, pkg := range []string{"fast", "slow"} {
		message := "cancel probe for example.com/cancel/" + pkg
		assertContains(t, message, stdout.String())
	}
}

// cancelRun starts a cancellable lint, waits until the slow package is being
// analyzed, signals only Glint's PID as editor integrations do, and checks
// that Glint exits promptly and leaves no vettool process behind.
func cancelRun(t *testing.T, binary, directory, cache string, sig syscall.Signal) (string, string) {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "started")
	command := exec.Command(binary, "-stdout", "./fast", "./slow")
	command.Dir = directory
	command.Env = environmentWith(os.Environ(), "GOCACHE", cache)
	command.Env = environmentWith(command.Env, "CANCELTOOL_STARTED", marker)
	command.Env = environmentWith(command.Env, "CANCELTOOL_SLEEP", "30s")
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	assert.NoError(t, command.Start())

	pids := waitForSlowProcess(t, marker, "example.com/cancel/slow")
	assert.NoError(t, command.Process.Signal(sig))

	done := make(chan error, 1)
	go func() {
		done <- command.Wait()
	}()
	select {
	case err := <-done:
		assert.Equal(t, 128+int(sig), exitCode(t, err))
	case <-time.After(5 * time.Second):
		_ = command.Process.Kill()
		t.Fatal("glint did not exit promptly after cancellation")
	}

	waitForProcessesGone(t, pids)
	return stdout.String(), stderr.String()
}

func buildCancelTool(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "canceltool")
	command := exec.Command("go", "build", "-buildvcs=false", "-o", binary, "./internal/testcmd/canceltool")
	output, err := command.CombinedOutput()
	assertCommandSucceeded(t, err, string(output))
	return binary
}

func newCancelModule(t *testing.T) string {
	t.Helper()
	module := filepath.Join(t.TempDir(), "module")
	for _, pkg := range []string{"fast", "slow"} {
		directory := filepath.Join(module, pkg)
		assert.NoError(t, os.MkdirAll(directory, 0o755))
		writeTestFile(t, filepath.Join(directory, pkg+".go"), "package "+pkg+"\n\nconst Value = 1\n")
	}
	writeTestFile(t, filepath.Join(module, "go.mod"), "module example.com/cancel\n\ngo 1.25.0\n")
	return module
}

// waitForSlowProcess polls the marker written by canceltool analyzers and
// returns the PIDs that analyzed the given package.
func waitForSlowProcess(t *testing.T, marker, pkg string) []int {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		content, err := os.ReadFile(marker)
		if !os.IsNotExist(err) {
			assert.NoError(t, err)
		}
		var pids []int
		for line := range strings.SplitSeq(strings.TrimSpace(string(content)), "\n") {
			fields := strings.Fields(line)
			if len(fields) != 2 || fields[1] != pkg {
				continue
			}
			pid, err := strconv.Atoi(fields[0])
			assert.NoError(t, err)
			pids = append(pids, pid)
		}
		if len(pids) > 0 {
			return pids
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for canceltool to analyze %s", pkg)
	return nil
}

func waitForProcessesGone(t *testing.T, pids []int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for _, pid := range pids {
		for !processGone(pid) {
			if time.Now().After(deadline) {
				t.Fatalf("cancelled run leaked vettool process %d", pid)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
}

func processGone(pid int) bool {
	if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
		return true
	}
	// A killed child can linger as a zombie until its new parent reaps it.
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	index := strings.LastIndexByte(string(data), ')')
	return index >= 0 && index+2 < len(data) && data[index+2] == 'Z'
}

func exitCode(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 0
	}
	var exitError *exec.ExitError
	if !check.True(t, errors.As(err, &exitError)) {
		t.Logf("wait: %v", err)
		t.FailNow()
	}
	return exitError.ExitCode()
}
