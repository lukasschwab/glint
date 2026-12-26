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
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build cacheprobe: %v\n%s", err, output)
	}

	t.Run("dependency result cannot poison later root", func(t *testing.T) {
		module := newProbeModule(t, filepath.Join(t.TempDir(), "target"), true)
		cache := t.TempDir()

		rootOutput := runProbe(t, binary, module, cache, "./root")
		if !strings.Contains(rootOutput, "cache probe for example.com/target/root") {
			t.Fatalf("root output missing diagnostic:\n%s", rootOutput)
		}
		depOutput := runProbe(t, binary, module, cache, "./dep")
		if !strings.Contains(depOutput, "cache probe for example.com/target/dep") {
			t.Fatalf("dependency output was poisoned by VetxOnly cache entry:\n%s", depOutput)
		}
		warmOutput := runProbe(t, binary, module, cache, "./dep")
		if warmOutput != depOutput {
			t.Fatalf("warm diagnostics changed:\nfirst:\n%s\nwarm:\n%s", depOutput, warmOutput)
		}
		// The reverse transition must not replay diagnostic output from
		// a package that is now only a dependency.
		if strings.Contains(rootOutput, "cache probe for example.com/target/dep") {
			t.Fatalf("dependency reported a diagnostic:\n%s", rootOutput)
		}
		reverseCache := t.TempDir()
		runProbe(t, binary, module, reverseCache, "./dep")
		reverseOutput := runProbe(t, binary, module, reverseCache, "./root")
		if strings.Contains(reverseOutput, "cache probe for example.com/target/dep") {
			t.Fatalf("cached root diagnostics leaked into dependency output:\n%s", reverseOutput)
		}
	})

	t.Run("reuse diagnostic roots across target sets", func(t *testing.T) {
		module := newProbeModule(t, filepath.Join(t.TempDir(), "target"), true)
		cache := t.TempDir()
		trace := t.TempDir()
		t.Setenv("CACHEPROBE_TRACE", trace)

		runProbe(t, binary, module, cache, "./dep")
		marker := filepath.Join(trace, base64.RawURLEncoding.EncodeToString([]byte("example.com/target/dep")))
		if err := os.Remove(marker); err != nil {
			t.Fatalf("first invocation did not analyze dep: %v", err)
		}
		result := runProbe(t, binary, module, cache, "./...")
		if !strings.Contains(result, "cache probe for example.com/target/dep") ||
			!strings.Contains(result, "cache probe for example.com/target/root") ||
			!strings.Contains(result, "dependency fact from example.com/target/dep") {
			t.Fatalf("second invocation lost diagnostics or facts:\n%s", result)
		}
		if _, err := os.Stat(marker); !os.IsNotExist(err) {
			t.Fatalf("expected cached dep root, stat marker: %v", err)
		}
	})

	t.Run("relative targets include their semantic working directory", func(t *testing.T) {
		module := newProbeModule(t, filepath.Join(t.TempDir(), "target"), true)
		cache := t.TempDir()

		rootOutput := runProbe(t, binary, filepath.Join(module, "root"), cache, "./...")
		if !strings.Contains(rootOutput, "cache probe for example.com/target/root") {
			t.Fatalf("subdirectory output missing diagnostic:\n%s", rootOutput)
		}
		moduleOutput := runProbe(t, binary, module, cache, "./...")
		if !strings.Contains(moduleOutput, "cache probe for example.com/target/dep") {
			t.Fatalf("module-root output reused subdirectory VetxOnly entry:\n%s", moduleOutput)
		}
	})

	t.Run("shared cache preserves paths between worktrees", func(t *testing.T) {
		base := t.TempDir()
		first := newProbeModule(t, filepath.Join(base, "first"), false)
		second := newProbeModule(t, filepath.Join(base, "second"), false)
		cache := t.TempDir()

		firstOutput := runProbe(t, binary, first, cache, "./...")
		secondOutput := runProbe(t, binary, second, cache, "./...")
		if !strings.Contains(firstOutput, filepath.Join(first, "dep", "dep.go")) {
			t.Fatalf("first output has wrong path:\n%s", firstOutput)
		}
		if !strings.Contains(secondOutput, filepath.Join(second, "dep", "dep.go")) {
			t.Fatalf("second output has wrong path:\n%s", secondOutput)
		}
		if strings.Contains(secondOutput, first) {
			t.Fatalf("second output leaked first worktree path:\n%s", secondOutput)
		}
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
			if !strings.Contains(output, related) {
				t.Fatalf("related diagnostic is not using current dependency position %q:\n%s", related, output)
			}
			if directory == second && strings.Contains(output, first) {
				t.Fatalf("second worktree's diagnostics leaked first worktree paths:\n%s", output)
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
				if err := os.MkdirAll(path, 0o755); err != nil {
					t.Fatal(err)
				}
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
			if !strings.Contains(output, related) {
				t.Fatalf("related diagnostic is not using current workspace dependency position %q:\n%s", related, output)
			}
			if directory == second && strings.Contains(output, first) {
				t.Fatalf("second workspace's diagnostics leaked first workspace paths:\n%s", output)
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
			if err != nil {
				t.Fatalf("apply fix in %s: %v\n%s", directory, err, output)
			}
			content, err := os.ReadFile(filepath.Join(directory, "dep", "dep.go"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(content), "const Value = 2") {
				t.Fatalf("fix was applied to the wrong worktree; %s contains:\n%s", directory, content)
			}
			if directory == first {
				writeTestFile(t, firstFile, edited)
			}
		}
		if content, err := os.ReadFile(firstFile); err != nil || string(content) != edited {
			t.Fatalf("first worktree edit lost: %q, %v", content, err)
		}
	})
}

func newProbeModule(t *testing.T, directory string, withRoot bool) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(directory, "dep"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(directory, "go.mod"), "module example.com/target\n\ngo 1.25.0\n")
	writeTestFile(t, filepath.Join(directory, "dep", "dep.go"), "package dep\n\nconst Value = 1\n")
	if withRoot {
		if err := os.MkdirAll(filepath.Join(directory, "root"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(directory, "root", "root.go"), "package root\n\nimport \"example.com/target/dep\"\n\nconst Value = dep.Value\n")
	}
	return directory
}

func writeTestFile(t *testing.T, filename, content string) {
	t.Helper()
	if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runProbe(t *testing.T, binary, directory, cache string, patterns ...string) string {
	t.Helper()
	output, err := executeProbe(binary, directory, cache, patterns...)
	if !isDiagnosticExit(err) {
		t.Fatalf("run cacheprobe: %v\n%s", err, output)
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
				if stdout != "" || stderr != "" {
					t.Fatalf("cancelled run published output:\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
				}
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
	if code := exitCode(t, command.Run()); code != 3 {
		t.Fatalf("exit code = %d, want 3\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}
	for _, pkg := range []string{"fast", "slow"} {
		message := "cancel probe for example.com/cancel/" + pkg
		if !strings.Contains(stdout.String(), message) {
			t.Fatalf("completed run lost diagnostic %q:\n%s", message, stdout.String())
		}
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
	if err := command.Start(); err != nil {
		t.Fatalf("start glint: %v", err)
	}

	pids := waitForSlowProcess(t, marker, "example.com/cancel/slow")
	if err := command.Process.Signal(sig); err != nil {
		t.Fatalf("signal glint: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- command.Wait()
	}()
	select {
	case err := <-done:
		if code := exitCode(t, err); code != 128+int(sig) {
			t.Fatalf("exit code = %d, want %d", code, 128+int(sig))
		}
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
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build canceltool: %v\n%s", err, output)
	}
	return binary
}

func newCancelModule(t *testing.T) string {
	t.Helper()
	module := filepath.Join(t.TempDir(), "module")
	for _, pkg := range []string{"fast", "slow"} {
		directory := filepath.Join(module, pkg)
		if err := os.MkdirAll(directory, 0o755); err != nil {
			t.Fatal(err)
		}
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
		if err != nil && !os.IsNotExist(err) {
			t.Fatalf("read marker: %v", err)
		}
		var pids []int
		for line := range strings.SplitSeq(strings.TrimSpace(string(content)), "\n") {
			fields := strings.Fields(line)
			if len(fields) != 2 || fields[1] != pkg {
				continue
			}
			pid, err := strconv.Atoi(fields[0])
			if err != nil {
				t.Fatalf("parse marker line %q: %v", line, err)
			}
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
	if !errors.As(err, &exitError) {
		t.Fatalf("wait: %v", err)
	}
	return exitError.ExitCode()
}
