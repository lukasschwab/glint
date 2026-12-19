package glint

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/version"
	"io"
	"os"
	"os/exec"
	"strings"
)

// goEnvironment describes the go command that will run vet, which may differ
// from the toolchain that built Glint (e.g. due to GOTOOLCHAIN or go.mod).
type goEnvironment struct {
	GOVERSION string
	GOROOT    string
	GOFLAGS   string
	GOMOD     string
	GOWORK    string
}

func vetCacheScope(options userOptions) (string, error) {
	command := exec.Command("go", "env", "-json", "GOVERSION", "GOROOT", "GOFLAGS", "GOMOD", "GOWORK")
	command.Stderr = os.Stderr
	output, err := command.Output()
	if err != nil {
		return "", err
	}
	var environment goEnvironment
	if err := json.Unmarshal(output, &environment); err != nil {
		return "", err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return cacheScopeFor(environment, cwd, options)
}

func cacheScopeFor(environment goEnvironment, cwd string, options userOptions) (string, error) {
	var scope []string
	if !vetHashesPaths(environment.GOVERSION) {
		// Before Go 1.28, the vet key includes the package's compilation
		// action ID. With -trimpath=false it includes absolute package paths,
		// except for GOROOT. Separate GOROOTs and module/workspace contexts:
		// vet exports contain absolute filenames even for standard packages,
		// and newer pass.Module fields can depend on the workspace.
		project := environment.GOMOD
		if environment.GOWORK != "" && environment.GOWORK != "off" {
			project = environment.GOWORK
		}
		scope = append(scope, "goroot="+environment.GOROOT, "project="+project, "goflags="+environment.GOFLAGS)
		// An overlay's replacement filenames may differ even if its source
		// contents (and thus the old compilation action key) are identical.
		// Do not share vet results across legacy overlay invocations.
		if strings.Contains(environment.GOFLAGS, "-overlay") || hasOverlay(options.args) {
			scope = append(scope, "overlay="+rand.Text())
		}
	}
	if !vetHashesRootRole(environment.GOVERSION) {
		// Older releases do not hash VetxOnly. A dependency-only entry can
		// hide diagnostics when the package is later requested as a root,
		// or root diagnostics can leak from a dependency. Preserve the
		// invocation-wide scope for these releases.
		scope = append(scope, "cwd="+cwd)
		scope = append(scope, options.args...)
		// A workspace edit can change the meaning of package patterns even
		// without changing the command line.
		if environment.GOWORK != "" && environment.GOWORK != "off" {
			data, err := os.ReadFile(environment.GOWORK)
			if err != nil {
				return "", err
			}
			scope = append(scope, "workspace="+string(data))
		}
	}
	if options.fix && !options.diff {
		// Fix archives contain filenames and are replayed by go vet. Keep
		// the absolute invocation directory in their cache scope.
		scope = append(scope, "fix-directory="+cwd)
	}
	if len(scope) == 0 {
		return "", nil
	}
	return invocationScope(scope), nil
}

func hasOverlay(args []string) bool {
	for _, arg := range args {
		if arg == "-overlay" || strings.HasPrefix(arg, "-overlay=") {
			return true
		}
	}
	return false
}

// Go issue #81757: VetxOnly became part of the vet action key in Go
// 1.26.9, 1.27.2, and 1.28rc1. Use the release-specific patch boundaries;
// 1.27.0, for example, is newer than 1.26.9 but lacks the fix.
func vetHashesRootRole(v string) bool {
	if !knownGoVersion(v) {
		return false
	}
	switch version.Lang(v) {
	case "go1.26":
		return version.Compare(v, "go1.26.9") >= 0
	case "go1.27":
		return version.Compare(v, "go1.27.2") >= 0
	default:
		return vetHashesPaths(v)
	}
}

func vetHashesPaths(v string) bool {
	// Go 1.28's vet key hashes the config's package directory, module,
	// and source filenames directly instead of using the compile action ID.
	return knownGoVersion(v) && version.Compare(v, "go1.28rc1") >= 0
}

func knownGoVersion(v string) bool {
	// Be conservative for development builds and custom toolchains.
	return version.IsValid(v) && !strings.Contains(v, "-")
}

func invocationScope(args []string) string {
	hash := sha256.New()
	for _, arg := range args {
		_, _ = io.WriteString(hash, arg)
		_, _ = hash.Write([]byte{0})
	}
	return fmt.Sprintf("%x", hash.Sum(nil))
}
