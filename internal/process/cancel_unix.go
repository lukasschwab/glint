//go:build unix

package process

import (
	"os"
	"os/exec"
	"syscall"
)

// isolateProcessGroup starts command in its own process group. Signal
// delivery can then reach go vet and every tool it spawns at once, even when
// the caller only signals Glint's PID.
func isolateProcessGroup(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// signalProcessTree delivers sig to the command's process group. force uses
// SIGKILL; otherwise SIGTERM gives the tree a chance to exit.
func signalProcessTree(command *exec.Cmd, sig os.Signal, force bool) {
	if command.Process == nil {
		return
	}
	pid := command.Process.Pid
	if pid <= 0 {
		return
	}
	if force || sig == nil {
		sig = syscall.SIGKILL
	}
	// Negating the PID targets the whole group created by isolateProcessGroup.
	_ = syscall.Kill(-pid, sig.(syscall.Signal))
}
