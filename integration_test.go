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

// Embed the probes so edits invalidate test results even though subprocesses build them.
//
//go:embed testdata/cacheprobe/main.go
var cacheProbeSource string

//go:embed testdata/cancelprobe/main.go
var cancelProbeSource string

func TestCachedBackendCorrectness(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}

	binary := buildProbe(t, "cacheprobe", cacheProbeSource)

	t.Run("cold and warm diagnostics with dependency facts", func(t *testing.T) {
		t.Parallel()
		module := newProbeModule(t, filepath.Join(t.TempDir(), "target"), true)
		cache := t.TempDir()
		trace := t.TempDir()
		env := []string{"GOCACHE=" + cache, "CACHEPROBE_TRACE=" + trace}

		cold := runProbe(t, binary, module, env, "./root")
		assertContains(t, filepath.Join(module, "root", "root.go")+":1:1: cache probe for example.com/target/root", cold)
		assertContains(t, filepath.Join(module, "dep", "dep.go")+":3:7: \tdependency fact from example.com/target/dep", cold)
		assertNotContains(t, "cache probe for example.com/target/dep", cold)

		// Both packages must be analyzed on a cold run. A warm run should
		// replay the same diagnostics without invoking the analyzer again.
		for _, pkg := range []string{"dep", "root"} {
			marker := filepath.Join(trace, base64.RawURLEncoding.EncodeToString([]byte("example.com/target/"+pkg)))
			assert.NoError(t, os.Remove(marker))
		}
		warm := runProbe(t, binary, module, env, "./root")
		assert.Equal(t, cold, warm)
		entries, err := os.ReadDir(trace)
		assert.NoError(t, err)
		assert.Equal(t, 0, len(entries))
	})

	t.Run("applying fixes is scoped to each worktree", func(t *testing.T) {
		t.Parallel()
		base := t.TempDir()
		first := newProbeModule(t, filepath.Join(base, "first"), false)
		second := newProbeModule(t, filepath.Join(base, "second"), false)
		cache := t.TempDir()

		const edited = "package dep\n\nconst Value = 99\n"
		firstFile := filepath.Join(first, "dep", "dep.go")
		for _, directory := range []string{first, second} {
			output, err := executeProbe(binary, directory, []string{"GOCACHE=" + cache}, "-trimpath", "-fix", "./dep")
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

func TestOutputExitStatus(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}

	binary := buildProbe(t, "cacheprobe", cacheProbeSource)
	module := newProbeModule(t, t.TempDir(), false)
	for _, pkg := range []string{"clean", "failure"} {
		dir := filepath.Join(module, pkg)
		assert.NoError(t, os.Mkdir(dir, 0o755))
		writeTestFile(t, filepath.Join(dir, pkg+".go"), "package "+pkg+"\n")
	}
	env := []string{"GOCACHE=" + t.TempDir()}
	for _, tc := range []struct {
		name     string
		patterns []string
		status   int
		message  string
	}{
		{"clean", []string{"./clean"}, 0, ""},
		{"diagnostic", []string{"./dep"}, 3, "cache probe for example.com/target/dep"},
		{"analyzer error", []string{"./failure"}, 1, "cache probe failed"},
		{"mixed", []string{"./dep", "./failure"}, 1, "cache probe failed"},
		{"backend error", []string{"./dep", "./missing"}, 1, "missing"},
	} {
		for _, flag := range []string{"-json=false", "-json"} {
			t.Run(tc.name+"/"+flag, func(t *testing.T) {
				args := append([]string{flag}, tc.patterns...)
				output, err := executeProbe(binary, module, env, args...)
				if tc.message != "" {
					assertContains(t, tc.message, output)
				}
				assert.Equal(t, tc.status, exitCode(t, err))
			})
		}
	}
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

func runProbe(t *testing.T, binary, directory string, env []string, patterns ...string) string {
	t.Helper()
	output, err := executeProbe(binary, directory, env, patterns...)
	if !check.True(t, isDiagnosticExit(err)) {
		t.Logf("run cacheprobe: expected exit code 3, got %v\n%s", err, output)
		t.FailNow()
	}
	return output
}

func executeProbe(binary, directory string, env []string, patterns ...string) (string, error) {
	args := append([]string{"-stdout"}, patterns...)
	//nolint:forbidigotest // Exercise Go's cache across independent Glint invocations.
	command := exec.Command(binary, args...)
	command.Dir = directory
	command.Env = append(command.Environ(), env...)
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

func TestCancellationTerminatesSubprocessTree(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}
	if runtime.GOOS == "windows" {
		t.Skip("process-group termination is Unix-specific")
	}

	binary := buildProbe(t, "cancelprobe", cancelProbeSource)
	cache := t.TempDir()
	module := newCancelModule(t)

	// Keep these cycles serial: they reuse one module and cache like an editor session.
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
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}
	if runtime.GOOS == "windows" {
		t.Skip("process-group termination is Unix-specific")
	}

	binary := buildProbe(t, "cancelprobe", cancelProbeSource)
	cache := t.TempDir()
	module := newCancelModule(t)

	cancelRun(t, binary, module, cache, syscall.SIGTERM)

	//nolint:forbidigotest // Verify a fresh process can reuse the cache after cancellation.
	command := exec.Command(binary, "-stdout", "./fast", "./slow")
	command.Dir = module
	command.Env = append(command.Environ(), "GOCACHE="+cache)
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
	//nolint:forbidigotest // Signal delivery and process cleanup require a real process tree.
	command := exec.Command(binary, "-stdout", "./fast", "./slow")
	command.Dir = directory
	command.Env = append(command.Environ(),
		"GOCACHE="+cache,
		"CANCELPROBE_STARTED="+marker,
		"CANCELPROBE_SLEEP=30s",
	)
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

func buildProbe(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	writeTestFile(t, source, content)
	binary := filepath.Join(dir, name)
	// Reuse the build cache for the tool, but isolate each scenario's analysis cache.
	//nolint:forbidigotest // Integration tests need real vettool executables.
	command := exec.Command("go", "build", "-buildvcs=false", "-o", binary, source)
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

// waitForSlowProcess polls the marker written by cancelprobe analyzers and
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
	t.Fatalf("timed out waiting for cancelprobe to analyze %s", pkg)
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

//go:embed testdata/contextprobe/main.go
var contextProbeSource string

func TestContextcheckConsumedDirective(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds and runs an integration-test vettool")
	}
	binary := buildProbe(t, "contextprobe", contextProbeSource)
	module := t.TempDir()
	writeTestFile(t, filepath.Join(module, "go.mod"), "module example.com/org/demo\n\ngo 1.26.0\n")
	for _, pkg := range []string{"worker", "caller"} {
		assert.NoError(t, os.Mkdir(filepath.Join(module, pkg), 0o755))
	}
	writeTestFile(t, filepath.Join(module, "caller", "caller.go"), `package caller
import (
	"context"
	"example.com/org/demo/worker"
)
func Call(ctx context.Context) {
	_, cancel := context.WithCancel(ctx)
	defer cancel()
	worker.Detached()
}
`)
	worker := filepath.Join(module, "worker", "worker.go")
	const directive = "//nolint:contextcheck // intentionally independent"
	const source = `package worker
import "context"
` + directive + `
func Detached() { consume(context.TODO()) }
func consume(ctx context.Context) { _ = ctx.Err() }
`
	writeTestFile(t, worker, source)
	output, err := executeProbe(binary, module, nil, "./worker", "./caller")
	assertCommandSucceeded(t, err, output)
	assert.Equal(t, "", output)

	writeTestFile(t, worker, strings.Replace(source, directive, "", 1))
	output = runProbe(t, binary, module, nil, "./worker", "./caller")
	assertContains(t, "Function `Detached` should pass the context parameter", output)

	writeTestFile(t, worker, strings.Replace(source, directive, "//nolint:contextcheck,printf", 1)+`
//nolint:contextcheck
func withContext(ctx context.Context) { _ = ctx.Err() }
`)
	output = runProbe(t, binary, module, nil, "./worker")
	assertContains(t, "unused nolint directive for printf", output)
	assertContains(t, "unused nolint directive for contextcheck", output)
	check.Equal(t, 2, strings.Count(output, "unused nolint directive"))
}
