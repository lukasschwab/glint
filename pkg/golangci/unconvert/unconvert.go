// Package unconvert adapts unconvert to go/analysis.
package unconvert

import (
	"fmt"
	"go/token"
	"sync"

	upstream "github.com/golangci/unconvert"
	"github.com/lukasschwab/glint/internal/unadjusted"
	"golang.org/x/tools/go/analysis"
)

// Config holds unconvert's optional settings. The zero value uses its default
// behavior.
type Config struct {
	// Safe is a more conservative, experimental mode.
	Safe bool
	// FastMath permits removing floating-point conversions that force rounding.
	FastMath bool
}

// New returns an unconvert analyzer that reports unnecessary conversions.
func New() *analysis.Analyzer {
	return NewWithConfig(Config{})
}

// Upstream uses process-wide settings instead of per-analysis configuration.
// Serialize access so analyzers with different settings can coexist safely.
var settingsMu sync.Mutex

// NewWithConfig returns an unconvert analyzer with the specified options.
func NewWithConfig(config Config) *analysis.Analyzer {
	return &analysis.Analyzer{
		Name:     "unconvert",
		Doc:      "reports unnecessary type conversions",
		Requires: []*analysis.Analyzer{unadjusted.Analyzer},
		Run: func(pass *analysis.Pass) (any, error) {
			files := pass.ResultOf[unadjusted.Analyzer].(unadjusted.Files)
			unadjustedPass := *pass
			unadjustedPass.Fset = files.Fset
			positions := run(&unadjustedPass, config)
			for _, issue := range positions {
				f := files.Originals[issue.Filename]
				// Upstream deliberately discards Offset; line and column are
				// both one-based and Column is measured in bytes.
				if f == nil || issue.Line < 1 || issue.Line > f.LineCount() || issue.Column < 1 {
					return nil, fmt.Errorf("unexpected unconvert position: %s", issue)
				}
				pos := f.LineStart(issue.Line) + token.Pos(issue.Column-1)
				if pos > f.End() || f.PositionFor(pos, false).Line != issue.Line {
					return nil, fmt.Errorf("unexpected unconvert position: %s", issue)
				}
				pass.Reportf(pos, "unnecessary conversion")
			}
			return nil, nil
		},
	}
}

func run(pass *analysis.Pass, config Config) []token.Position {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	upstream.SetSafe(config.Safe)
	upstream.SetFastMath(config.FastMath)
	defer upstream.SetSafe(false)
	defer upstream.SetFastMath(false)
	return upstream.Run(pass)
}
