//go:build !unix

package process

import (
	"os"
	"os/exec"
)

// isolateProcessGroup is a no-op on platforms without process groups, such as
// Windows. Cancellation falls back to killing the direct go vet process.
func isolateProcessGroup(*exec.Cmd) {}

// signalProcessTree terminates the direct go vet process. Descendants may
// survive; platforms without process groups cannot address them by PID alone.
func signalProcessTree(command *exec.Cmd, _ os.Signal, _ bool) {
	if command.Process != nil {
		_ = command.Process.Kill()
	}
}
