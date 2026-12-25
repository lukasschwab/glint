package glint

import (
	"bytes"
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
		for cycle := 0; cycle < 3; cycle++ {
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
		for _, line := range strings.Split(strings.TrimSpace(string(content)), "\n") {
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
