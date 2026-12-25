// Package govet provides golangci-lint's default vet checks without importing Staticcheck.
package govet

import (
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/inline"
	"golang.org/x/tools/go/analysis/suite/vet"
)

// Analyzers returns a fresh slice of the default vet analyzers.
func Analyzers() []*analysis.Analyzer {
	var result []*analysis.Analyzer
	for _, a := range vet.Suite {
		switch a.Name {
		case "loopclosure", "scannererr", "sqlrowserr":
			continue
		}
		result = append(result, a)
	}
	return append(result, inline.Analyzer)
}
