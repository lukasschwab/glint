// Package exclusions implements golangci-lint v2.16 exclusion presets.
// Each function filters matching analyzers in place. Apply presets once before
// glint.Main. They do not disable checks or change analyzer results or facts.
// Matching depends on analyzer names and diagnostic wording.
//
// See https://github.com/golangci/golangci-lint/blob/v2.16.0/pkg/result/processors/exclusion_presets.go
package exclusions

import (
	"regexp"

	"github.com/lukasschwab/glint/pkg/diagnostics"
	"golang.org/x/tools/go/analysis"
)

// Comments applies the comments preset to Staticcheck and revive.
func Comments(checks []*analysis.Analyzer) {
	for _, a := range checks {
		switch a.Name {
		case "ST1000", "ST1020", "ST1021", "ST1022":
			diagnostics.Filter(a, dropAll)
		case "revive":
			diagnostics.Filter(a, keepRevive)
		}
	}
}

// CommonFalsePositives applies the common-false-positives preset to gosec.
func CommonFalsePositives(checks []*analysis.Analyzer) {
	for _, a := range checks {
		if a.Name == "gosec" {
			diagnostics.Filter(a, keepCommon)
		}
	}
}

// Legacy applies the legacy preset to vet, Staticcheck and gosec.
func Legacy(checks []*analysis.Analyzer) {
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
