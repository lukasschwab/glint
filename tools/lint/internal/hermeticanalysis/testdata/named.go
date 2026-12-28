package runs

import (
	. "os"

	"golang.org/x/tools/go/analysis"
)

func run(*analysis.Pass) (any, error) {
	return ReadFile("config") // want `os.ReadFile .*pass.ReadFile`
}

func (fake) run(*analysis.Pass) (any, error) {
	return Environ(), nil // want `os.Environ .*cache key`
}
