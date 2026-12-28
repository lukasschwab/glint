package golangci

import (
	_ "embed"
	"testing"

	"github.com/kisielk/errcheck/errcheck"
	"github.com/lukasschwab/glint/pkg/nolint"
	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestPresets(t *testing.T) {
	t.Parallel()
	cases := []struct {
		preset, analyzer, text string
		excluded               bool
	}{
		{"comments", "ST1000", "at least one file in a package should have a package comment", true},
		{"comments", "ST1020", "wrong comment", true},
		{"comments", "ST1021", "wrong comment", true},
		{"comments", "ST1022", "wrong comment", true},
		{"comments", "ST1003", "bad name", false},
		{"comments", "SA4011", "ineffective break statement", false},
		{"comments", "revive", `exported method T.F should have comment or be unexported`, true},
		{"comments", "revive", `exported const F should have comment (or a comment on this block) or be unexported`, true},
		{"comments", "revive", `package comment should be of the form "Package p..."`, true},
		{"comments", "revive", `comment on exported type F should be of the form "F ..."`, true},
		{"comments", "revive", `should have a package comment`, true},
		{"comments", "revive", `exported function F returns unexported type`, false},
		{"comments", "custom", `should have a package comment`, false},
		{"std-error-handling", "errcheck", "Error return value of `file.Close` is not checked", true},
		{"std-error-handling", "errcheck", "Error return value of `fmt.Fprintf` is not checked", true},
		{"std-error-handling", "errcheck", "error return value of `OS.RemoveAll` is not checked", true},
		{"std-error-handling", "errcheck", "Error return value of `os.Stdout.Write` is not checked", true},
		{"std-error-handling", "errcheck", "Error return value of `stderr.Sync` is not checked", true},
		{"std-error-handling", "errcheck", "Error return value of `os.Setenv` is not checked", true},
		{"std-error-handling", "errcheck", "Error return value of `os.Unsetenv` is not checked", true},
		{"std-error-handling", "errcheck", "Error return value of `buf.FLUSH` is not checked", true},
		{"std-error-handling", "errcheck", "Error return value of `os.Open` is not checked", false},
		{"std-error-handling", "errcheck", "Error return value of `os.Stdout2.Write` is not checked", false},
		{"std-error-handling", "errcheck", "Error return value of `f.CloseWithError` is not checked", false},
		{"std-error-handling", "errcheck", "unchecked error", false},
		{"std-error-handling", "errcheck", "error return value is not checked", false},
		{"std-error-handling", "other", "Error return value of `f.Close` is not checked", false},
		{"common-false-positives", "gosec", "G103: Use of unsafe calls should be audited", true},
		{"common-false-positives", "gosec", "G204: Subprocess launched with variable", true},
		{"common-false-positives", "gosec", "G304: [CWE-22] Potential file inclusion via variable (Severity: MEDIUM, Confidence: HIGH)", true},
		{"common-false-positives", "gosec", "G104: Errors unhandled", false},
		{"common-false-positives", "gosec", "G204: Subprocess launched with constant", false},
		{"common-false-positives", "gosec", "G303: Potential file inclusion via variable", false},
		{"common-false-positives", "custom", "G103: Use of unsafe calls should be audited", false},
		{"legacy", "gosec", "G104: Errors unhandled", true},
		{"legacy", "gosec", "G301: [CWE-276] Expect directory permissions to be 0750 or less (Severity: MEDIUM, Confidence: HIGH)", true},
		{"legacy", "gosec", "G302: Expect file permissions to be 0600 or less", true},
		{"legacy", "gosec", "G307: Expect file permissions to be 0600 or less", true},
		{"legacy", "gosec", "G307: Unexpected umask", false},
		{"legacy", "gosec", "G304: Potential file inclusion via variable", false},
		{"legacy", "SA4011", "ineffective break statement", true},
		{"legacy", "SA4000", "identical expressions on both sides of operator", false},
		{"legacy", "unsafeptr", "possible misuse of unsafe.Pointer", true},
		{"legacy", "stdmethods", "method ReadByte() should have signature ReadByte() (byte, error)", true},
		{"legacy", "printf", "fmt.Sprintf call has arguments but no formatting directives", false},
		{"legacy", "custom", "possible misuse of unsafe.Pointer", false},
	}
	presets := map[string]func([]*analysis.Analyzer){
		"comments":               ExcludeComments,
		"std-error-handling":     ExcludeStdErrorHandling,
		"common-false-positives": ExcludeCommonFalsePositives,
		"legacy":                 ExcludeLegacy,
	}
	for _, tc := range cases {
		t.Run(tc.preset+"/"+tc.analyzer, func(t *testing.T) {
			a := &analysis.Analyzer{Name: tc.analyzer, Run: func(pass *analysis.Pass) (any, error) {
				pass.Report(analysis.Diagnostic{Message: tc.text})
				return nil, nil
			}}
			presets[tc.preset]([]*analysis.Analyzer{a})
			var reported bool
			_, err := a.Run(&analysis.Pass{Analyzer: a, Report: func(analysis.Diagnostic) { reported = true }})
			assert.NoError(t, err)
			assert.Equal(t, !tc.excluded, reported)
		})
	}
}

func TestPresetBeforeNolint(t *testing.T) {
	t.Parallel()
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"p/p.go": `package p
type resource struct{}
func (resource) Close() error { return nil }
func (resource) Save() error { return nil }
func f(r resource) {
	r.Close() //nolint:errcheck // want "unused nolint directive for errcheck"
	r.Save()  //nolint:errcheck
}
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)

	a := *errcheck.Analyzer
	roots := []*analysis.Analyzer{&a}
	ExcludeStdErrorHandling(roots)
	directives := nolint.New()
	directives.AttenuateAnalyzers(roots)
	analysistest.Run(t, dir, directives.Validator(roots, nolint.Validation{}), "p")
}

//go:embed testdata/preseterrors.go
var presetErrors string

func TestPresetsNativeErrcheck(t *testing.T) {
	// Copy the analyzer so this test doesn't change production diagnostic
	// reporting for other tests in the process. Flags remain shared.
	a := *errcheck.Analyzer
	blank := a.Flags.Lookup("blank").Value
	old := blank.String()
	assert.NoError(t, blank.Set("true"))
	t.Cleanup(func() { assert.NoError(t, blank.Set(old)) })
	ExcludeStdErrorHandling([]*analysis.Analyzer{&a})
	// Reuse the same analyzer across packages. Each needs its own call index.
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"preseterrors/main.go": presetErrors,
		"other/other.go": `package other
type writer struct{}
func (writer) Flush() error { return nil }
func (writer) Save() error { return nil }
func use(w writer) {
	w.Flush()
	w.Save() // want "unchecked error"
}
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, &a, "preseterrors", "other")
}
