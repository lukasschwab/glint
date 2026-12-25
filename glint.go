package glint

import (
	"bytes"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/unitchecker"
)

// Main runs analyzers as a go vet compatible tool. User invocations are
// delegated to go vet so compilation, facts, and diagnostics all use Go's
// content-addressed build cache.
func Main(analyzers ...*analysis.Analyzer) {
	progname := filepath.Base(os.Args[0])
	log.SetFlags(0)
	log.SetPrefix(progname + ": ")

	for _, analyzer := range analyzers {
		nolint.Wrap(analyzer)
	}
	if err := analysis.Validate(analyzers); err != nil {
		log.Fatal(err)
	}

	flag.String("glint.scope", "", "internal fix cache scope")

	if isUnitcheckerProtocolInvocation(os.Args[1:]) {
		unitchecker.Main(analyzers...)
		return
	}
	if hasConfigArgument(os.Args[1:]) {
		unitchecker.Main(vetxOnlyAnalyzers(analyzers, os.Args[1:])...)
		return
	}

	os.Exit(runUserCommand(os.Args[1:]))
}

func isUnitcheckerProtocolInvocation(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if args[0] == "help" {
		return true
	}
	for _, arg := range args {
		if arg == "-flags" || strings.HasPrefix(arg, "-V=") {
			return true
		}
	}
	return false
}

func hasConfigArgument(args []string) bool {
	for _, arg := range args {
		if strings.HasSuffix(arg, ".cfg") {
			return true
		}
	}
	return false
}

type userOptions struct {
	args      []string
	json      bool
	stdout    bool
	fix       bool
	diff      bool
	showUsage bool
}

func parseUserOptions(args []string) (userOptions, error) {
	var options userOptions
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-stdout":
			options.stdout = true
		case strings.HasPrefix(arg, "-stdout="):
			value, err := strconv.ParseBool(strings.TrimPrefix(arg, "-stdout="))
			if err != nil {
				return options, fmt.Errorf("invalid value for -stdout: %w", err)
			}
			options.stdout = value
		case arg == "-json":
			options.json = true
		case strings.HasPrefix(arg, "-json="):
			value, err := strconv.ParseBool(strings.TrimPrefix(arg, "-json="))
			if err != nil {
				return options, fmt.Errorf("invalid value for -json: %w", err)
			}
			options.json = value
		case arg == "-alternateTool":
			// vscode-go adds this compatibility flag to alternate linters.
		case arg == "-fix" || arg == "--fix":
			options.fix = true
			options.args = append(options.args, arg)
		case strings.HasPrefix(arg, "-fix="), strings.HasPrefix(arg, "--fix="):
			_, raw, _ := strings.Cut(arg, "=")
			value, err := strconv.ParseBool(raw)
			if err != nil {
				return options, fmt.Errorf("invalid value for -fix: %w", err)
			}
			options.fix = value
			options.args = append(options.args, arg)
		case arg == "-diff" || arg == "--diff":
			options.diff = true
			options.args = append(options.args, arg)
		case strings.HasPrefix(arg, "-diff="), strings.HasPrefix(arg, "--diff="):
			_, raw, _ := strings.Cut(arg, "=")
			value, err := strconv.ParseBool(raw)
			if err != nil {
				return options, fmt.Errorf("invalid value for -diff: %w", err)
			}
			options.diff = value
			options.args = append(options.args, arg)
		case arg == "-test":
			// go vet always analyzes test files. Do not translate this
			// multichecker compatibility flag to -tests: a linter may have
			// an analyzer named "tests", and enabling any analyzer by name
			// makes unitchecker disable every other analyzer.
		case strings.HasPrefix(arg, "-test="):
			value, err := strconv.ParseBool(strings.TrimPrefix(arg, "-test="))
			if err != nil {
				return options, fmt.Errorf("invalid value for -test: %w", err)
			}
			if !value {
				return options, fmt.Errorf("-test=false is not supported by the go vet backend")
			}
		case arg == "-h" || arg == "-help" || arg == "--help":
			options.showUsage = true
		default:
			options.args = append(options.args, arg)
		}
	}
	return options, nil
}

func runUserCommand(args []string) int {
	options, err := parseUserOptions(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "glint: %v\n", err)
		return 2
	}
	if options.showUsage || len(options.args) == 0 {
		printUsage(os.Stderr)
		if options.showUsage {
			return 0
		}
		return 2
	}

	executable, err := os.Executable()
	if err != nil {
		fmt.Fprintf(os.Stderr, "glint: locate executable: %v\n", err)
		return 1
	}
	if evaluated, err := filepath.EvalSymlinks(executable); err == nil {
		executable = evaluated
	}

	goArgs := []string{
		"vet",
		"-vettool=" + executable,
	}
	if options.fix && !options.diff {
		// Cached fix archives can overwrite files in a different checkout
		// under -trimpath. Give each mutating invocation a fresh vet key.
		goArgs = append(goArgs, "-glint.scope="+rand.Text())
	}
	structuredOutput := !options.fix && !options.diff
	if structuredOutput {
		goArgs = append(goArgs, "-json")
	}
	goArgs = append(goArgs, options.args...)

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command := exec.Command("go", goArgs...)
	command.Stdin = os.Stdin
	command.Stdout = &stdout
	command.Stderr = &stderr
	cancelled, runErr := runCommand(command)
	if cancelled != nil {
		// The caller abandoned this run, as an IDE does when another lint
		// starts. Publish neither partial diagnostics nor subprocess stderr.
		return signalExitCode(cancelled)
	}

	if stderr.Len() > 0 {
		_, _ = io.Copy(os.Stderr, &stderr)
	}

	output := stdout.Bytes()
	if !structuredOutput {
		if len(output) > 0 {
			_, _ = os.Stdout.Write(output)
		}
	} else if options.json {
		if len(output) > 0 {
			formatted, err := mergeAndFormatJSON(output)
			if err != nil {
				fmt.Fprintf(os.Stderr, "glint: parse analyzer JSON: %v\n", err)
				return 1
			}
			_, _ = os.Stdout.Write(formatted)
		}
	} else if len(output) > 0 {
		sink := io.Writer(os.Stderr)
		if options.stdout {
			sink = os.Stdout
		}
		diagnostics, analysisErrors, err := printTextOutput(sink, output)
		if err != nil {
			fmt.Fprintf(os.Stderr, "glint: parse analyzer JSON: %v\n", err)
			return 1
		}
		if analysisErrors > 0 {
			return 1
		}
		if diagnostics > 0 && runErr == nil {
			return 3
		}
	}

	if runErr != nil {
		var exitError *exec.ExitError
		if errors.As(runErr, &exitError) {
			return exitError.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "glint: run go vet: %v\n", runErr)
		return 1
	}
	return 0
}

const (
	// cancelGrace is how long go vet and its children get to exit after
	// SIGTERM before cancellation escalates to SIGKILL.
	cancelGrace = 500 * time.Millisecond
	// cancelReap bounds the wait for go vet to be reaped after SIGKILL. A
	// descendant that escaped the process group could keep the output pipes
	// open, and waiting for it would defeat prompt cancellation.
	cancelReap = 2 * time.Second
)

// runCommand runs command in its own process group. SIGINT and SIGTERM cancel
// the run by terminating the complete subprocess tree; a non-nil signal tells
// the caller to discard all output. A normal exit returns a nil signal and go
// vet's error.
func runCommand(command *exec.Cmd) (cancelled os.Signal, runErr error) {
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

// signalExitCode reports a shell-conventional exit status (128 + signal) for
// a cancelled run, distinguishing cancellation from diagnostics or failures.
func signalExitCode(sig os.Signal) int {
	if value, ok := sig.(syscall.Signal); ok {
		return 128 + int(value)
	}
	return 130
}

func printUsage(writer io.Writer) {
	_, _ = fmt.Fprintf(writer, `glint is a cached Go analysis driver.

Usage: glint [-flag] [package]

Run 'glint help' for analyzer details and flags.
`)
}
