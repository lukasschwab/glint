// Package process runs commands with process-tree cancellation.
package process

import (
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

const (
	// cancelGrace is how long go vet and its children get to exit after
	// SIGTERM before cancellation escalates to SIGKILL.
	cancelGrace = 500 * time.Millisecond
	// cancelReap bounds the wait for go vet to be reaped after SIGKILL. A
	// descendant that escaped the process group could keep the output pipes
	// open, and waiting for it would defeat prompt cancellation.
	cancelReap = 2 * time.Second
)

// Run runs command in its own process group. SIGINT and SIGTERM cancel
// the run by terminating the complete subprocess tree; a non-nil signal tells
// the caller to discard all output. A normal exit returns a nil signal and go
// vet's error.
func Run(command *exec.Cmd) (cancelled os.Signal, runErr error) {
	isolateProcessGroup(command)
	if err := command.Start(); err != nil {
		return nil, err
	}

	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- command.Wait()
	}()

	select {
	case err := <-waitDone:
		return nil, err
	case sig := <-signals:
		signalProcessTree(command, sig, false)
		grace := time.NewTimer(cancelGrace)
		defer grace.Stop()
		for {
			select {
			case err := <-waitDone:
				return sig, err
			case <-signals:
				// A second signal skips the rest of the grace period.
				signalProcessTree(command, sig, true)
				return waitForReap(waitDone, sig)
			case <-grace.C:
				signalProcessTree(command, sig, true)
				return waitForReap(waitDone, sig)
			}
		}
	}
}

func waitForReap(waitDone <-chan error, sig os.Signal) (os.Signal, error) {
	reap := time.NewTimer(cancelReap)
	defer reap.Stop()
	select {
	case err := <-waitDone:
		return sig, err
	case <-reap.C:
		return sig, nil
	}
}

// SignalExitCode reports a shell-conventional exit status (128 + signal) for
// a cancelled run, distinguishing cancellation from diagnostics or failures.
func SignalExitCode(sig os.Signal) int {
	if value, ok := sig.(syscall.Signal); ok {
		return 128 + int(value)
	}
	return 130
}
