package glint

import (
	"bytes"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"go/version"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	outputfmt "github.com/lukasschwab/glint/internal/output"
	"github.com/lukasschwab/glint/internal/process"
	"github.com/lukasschwab/glint/internal/vetx"
	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/unitchecker"
)

// Main runs analyzers as a go vet compatible tool. User invocations are
// delegated to go vet so compilation, facts, and diagnostics all use Go's
// content-addressed build cache.
func Main(analyzers ...*analysis.Analyzer) {
	MainWithOptions(Options{}, analyzers...)
}

// Options controls optional checks performed by the driver.
type Options struct {
	// ValidateDirectives enables nolintlint. Nil still honors suppressions.
	ValidateDirectives *nolint.Validation
}

// MainWithOptions runs Main with the supplied options. It configures
// analyzers in place; pass each analyzer only once.
func MainWithOptions(options Options, analyzers ...*analysis.Analyzer) {
	progname := filepath.Base(os.Args[0])
	log.SetFlags(0)
	log.SetPrefix(progname + ": ")

	directives := nolint.New()
	directives.AttenuateAnalyzers(analyzers)
	if cfg := options.ValidateDirectives; cfg != nil {
		analyzers = append(analyzers, directives.Validator(analyzers, *cfg))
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
		unitchecker.Main(vetx.Analyzers(analyzers, os.Args[1:])...)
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
	args         []string
	json         bool
	stdout       bool
	showAnalyzer bool
	fix          bool
	diff         bool
	showUsage    bool
}

func parseUserOptions(args []string) (userOptions, error) {
	var options userOptions
	for index := range args {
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
		case arg == "-show-analyzer":
			options.showAnalyzer = true
		case strings.HasPrefix(arg, "-show-analyzer="):
			value, err := strconv.ParseBool(strings.TrimPrefix(arg, "-show-analyzer="))
			if err != nil {
				return options, fmt.Errorf("invalid value for -show-analyzer: %w", err)
			}
			options.showAnalyzer = value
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

	// Query the toolchain selected in the target module. It may differ from
	// the toolchain used to build Glint.
	var goVersion bytes.Buffer
	versionCommand := exec.Command("go", "env", "GOVERSION")
	versionCommand.Stdout = &goVersion
	cancelled, versionErr := process.Run(versionCommand)
	if cancelled != nil {
		return process.SignalExitCode(cancelled)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	command := exec.Command("go", goArgs...)
	command.Stdin = os.Stdin
	command.Stdout = &stdout
	command.Stderr = &stderr
	cancelled, runErr := process.Run(command)
	if cancelled != nil {
		// The caller abandoned this run, as an IDE does when another lint
		// starts. Publish neither partial diagnostics nor subprocess stderr.
		return process.SignalExitCode(cancelled)
	}

	selectedVersion := strings.TrimSpace(goVersion.String())
	if versionErr == nil && hasVetCacheBug(selectedVersion) {
		fmt.Fprintf(os.Stderr, "glint: warning: %s: This version of Go has a known vet cache correctness bug (https://go.dev/issue/81757); use Go 1.26.9+ on the 1.26 line or Go 1.27.2+\n", selectedVersion)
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
			formatted, err := outputfmt.MergeAndFormatJSON(output)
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
		diagnostics, analysisErrors, err := outputfmt.PrintTextOutput(sink, output, options.showAnalyzer)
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
		if exitError, ok := errors.AsType[*exec.ExitError](runErr); ok {
			return exitError.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "glint: run go vet: %v\n", runErr)
		return 1
	}
	return 0
}

func hasVetCacheBug(goVersion string) bool {
	switch version.Lang(goVersion) {
	case "go1.26":
		return version.Compare(goVersion, "go1.26.9") < 0
	case "go1.27":
		return version.Compare(goVersion, "go1.27.2") < 0
	default:
		return false
	}
}

func printUsage(writer io.Writer) {
	_, _ = fmt.Fprintf(writer, `glint is a cached Go analysis driver.

Usage: glint [-flag] [package]

  -show-analyzer
        Append the analyzer name to each plain-text diagnostic.

Run 'glint help' for analyzer details and flags.
`)
}
