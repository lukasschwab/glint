// This file implements the four named presets in golangci-lint v2.16's
// linters.exclusions.presets setting. Each Exclude function corresponds to
// one preset. Apply it once to the analyzer suite before calling glint.Main.
// The functions filter diagnostics in place without disabling analyzers or
// changing their results or facts. Matching depends on analyzer names and
// diagnostic wording.
//
// See https://github.com/golangci/golangci-lint/blob/v2.16.0/pkg/result/processors/exclusion_presets.go

package golangci

import (
	"regexp"

	"github.com/lukasschwab/glint/pkg/diagnostics"
	"golang.org/x/tools/go/analysis"
)

// ExcludeComments applies golangci-lint's "comments" preset. It suppresses
// missing or malformed documentation comments on packages and exported
// declarations reported by Staticcheck (ST1000, ST1020–ST1022) and revive.
func ExcludeComments(checks []*analysis.Analyzer) {
	for _, a := range checks {
		switch a.Name {
		case "ST1000", "ST1020", "ST1021", "ST1022":
			diagnostics.Filter(a, dropAll)
		case "revive":
			diagnostics.Filter(a, keepRevive)
		}
	}
}

// ExcludeCommonFalsePositives applies golangci-lint's "common-false-positives"
// preset. It suppresses selected gosec warnings about unsafe calls (G103),
// subprocesses launched with variables (G204), and file inclusion through
// variables (G304). It has no effect on suites without gosec.
func ExcludeCommonFalsePositives(checks []*analysis.Analyzer) {
	for _, a := range checks {
		if a.Name == "gosec" {
			diagnostics.Filter(a, keepCommon)
		}
	}
}

// ExcludeLegacy applies golangci-lint's "legacy" preset. It suppresses vet
// warnings about unsafe.Pointer misuse and method signatures, Staticcheck's
// ineffective break check (SA4011), and selected gosec warnings about
// unhandled errors (G104) and permissions (G301, G302, G307).
func ExcludeLegacy(checks []*analysis.Analyzer) {
	for _, a := range checks {
		switch a.Name {
		case "unsafeptr", "stdmethods", "govet":
			diagnostics.Filter(a, keepVet)
		case "SA4011":
			diagnostics.Filter(a, dropAll)
		case "gosec":
			diagnostics.Filter(a, keepLegacy)
		}
	}
}

// ExcludeStdErrorHandling applies golangci-lint's "std-error-handling" preset.
// It suppresses errcheck findings for calls such as Close, Flush, Printf,
// os.Remove, and os.Setenv. Native errcheck reports only "unchecked error",
// so this preset inspects the call site to recover the name. Matching may
// differ from golangci-lint's formatted messages.
//
// Performance: this preset searches the syntax tree once per native errcheck
// finding. In a large block with many unchecked calls, the total cost can
// grow quadratically with the number of statements.
func ExcludeStdErrorHandling(checks []*analysis.Analyzer) {
	for _, a := range checks {
		if a.Name == "errcheck" {
			diagnostics.Filter(a, keepError)
		}
	}
}

// Native Staticcheck analyzers identify the check by name, not message.
func dropAll(*analysis.Pass, analysis.Diagnostic) bool { return false }

var (
	keepRevive = exceptMessages(
		`exported (.+) should have comment( \(or a comment on this block\))? or be unexported`,
		`package comment should be of the form "(.+)..."`,
		`comment on exported (.+) should be of the form "(.+)..."`,
		`should have a package comment`,
	)
	keepVet = exceptMessages(`possible misuse of unsafe.Pointer|should have signature`)
	// Some gosec adapters include a CWE label between the ID and message.
	keepCommon = exceptMessages(
		`G103: (\[CWE-[0-9]+\] )?Use of unsafe calls should be audited`,
		`G204: (\[CWE-[0-9]+\] )?Subprocess launched with variable`,
		`G304: (\[CWE-[0-9]+\] )?Potential file inclusion via variable`,
	)
	keepLegacy = exceptMessages(
		`G104`,
		`(G301|G302|G307): (\[CWE-[0-9]+\] )?Expect (directory permissions to be 0750|file permissions to be 0600) or less`,
	)
)

func exceptMessages(patterns ...string) diagnostics.Predicate {
	var skip []*regexp.Regexp
	for _, pattern := range patterns {
		skip = append(skip, regexp.MustCompile(pattern))
	}
	return func(_ *analysis.Pass, d analysis.Diagnostic) bool {
		for _, re := range skip {
			if re.MatchString(d.Message) {
				return false
			}
		}
		return true
	}
}
