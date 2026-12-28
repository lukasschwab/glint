package runs

import (
	system "os"
	"path/filepath"

	a "golang.org/x/tools/go/analysis"
)

var inline = &a.Analyzer{Run: func(pass *a.Pass) (any, error) {
	_, _ = pass.ReadFile("input.go")
	_, _ = system.ReadFile("input.go") // want `os.ReadFile .*pass.ReadFile`
	_, _ = (system.Open)("config")     // want `os.Open .*pass.ReadFile`
	// Already covered by forbidigo.
	_ = system.Getenv("DEBUG")
	_, _ = system.LookupEnv("HOME")
	_ = filepath.Walk(".", nil)    // want `path/filepath.Walk .*cache key`
	_ = filepath.WalkDir(".", nil) // want `path/filepath.WalkDir .*cache key`
	_, _ = system.ReadDir(".")     // want `os.ReadDir .*cache key`
	_, _ = filepath.Glob("*.go")   // want `path/filepath.Glob .*cache key`
	_ = filepath.Join("a", "b")
	os := fake{}
	os.ReadFile("input.go")
	os.Environ()
	read := system.ReadFile
	_, _ = read("config")
	_ = func() []string { return system.Environ() }
	return helper(pass)
}}

type fake struct{}

func (fake) ReadFile(string) {}
func (fake) Environ()        {}

func helper(*a.Pass) (any, error) {
	return system.ReadFile("config")
}

type other struct {
	Run func(*a.Pass) (any, error)
}

var unrelated = other{Run: func(*a.Pass) (any, error) {
	return system.ReadFile("config")
}}

var samePackage = a.Unrelated{Run: helper}

func configure(analyzer *a.Analyzer) {
	unrelated.Run = helper
	_ = system.Getenv("DEBUG")
	analyzer.Run = func(*a.Pass) (any, error) {
		return system.Environ(), nil // want `os.Environ .*cache key`
	}
}

type alias = a.Analyzer

var first = alias{Run: run}

func register(second *alias) {
	// Reusing an implementation should not duplicate the report.
	second.Run = (run)
	second.Run = fake{}.run
}
