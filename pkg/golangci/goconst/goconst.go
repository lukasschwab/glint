// Package goconst adapts goconst to go/analysis.
package goconst

import (
	"fmt"
	"maps"
	"slices"

	upstream "github.com/jgautheron/goconst"
	"github.com/lukasschwab/glint/internal/unadjusted"
	"golang.org/x/tools/go/analysis"
)

// DefaultConfig returns goconst settings corresponding to GolangCI-Lint's
// defaults. In particular, test files are included and function calls are
// excluded. Modify the returned configuration to apply project-specific rules.
func DefaultConfig() upstream.Config {
	return upstream.Config{
		MatchWithConstants: true,
		MinStringLength:    3,
		MinOccurrences:     3,
		NumberMin:          3,
		NumberMax:          3,
		ExcludeTypes:       map[upstream.Type]bool{upstream.Call: true},
	}
}

// New returns a goconst analyzer with DefaultConfig.
func New() *analysis.Analyzer {
	return NewWithConfig(DefaultConfig())
}

// NewWithConfig returns a goconst analyzer configured with upstream options.
// The configuration replaces the defaults. Its slices and map are copied.
func NewWithConfig(config upstream.Config) *analysis.Analyzer {
	config.IgnoreStrings = slices.Clone(config.IgnoreStrings)
	config.IgnoreFunctions = slices.Clone(config.IgnoreFunctions)
	config.ExcludeTypes = maps.Clone(config.ExcludeTypes)
	return &analysis.Analyzer{
		Name:     "goconst",
		Doc:      "reports repeated literals that could be constants",
		Requires: []*analysis.Analyzer{unadjusted.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			files := pass.ResultOf[unadjusted.Analyzer].(unadjusted.Files)
			issues, err := upstream.Run(pass.Files, files.Fset, pass.TypesInfo, &config)
			if err != nil {
				return nil, err
			}
			for _, issue := range issues {
				f := files.Originals[issue.Pos.Filename]
				if f == nil || issue.Pos.Offset < 0 || issue.Pos.Offset > f.Size() {
					return nil, fmt.Errorf("unexpected goconst position: %s", issue.Pos)
				}
				pos := f.Pos(issue.Pos.Offset)
				switch {
				case issue.DuplicateConst != "":
					pass.Reportf(pos, "constant with value %q duplicates %s", issue.Str, issue.DuplicateConst)
				case issue.MatchingConst != "":
					pass.Reportf(pos, "string %q has %d occurrences, use existing constant %s", issue.Str, issue.OccurrencesCount, issue.MatchingConst)
				default:
					pass.Reportf(pos, "string %q has %d occurrences, make it a constant", issue.Str, issue.OccurrencesCount)
				}
			}
			return nil, nil
		},
	}
}
