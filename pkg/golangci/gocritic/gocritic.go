// Package gocritic adapts go-critic checkers to go/analysis.
//
// Performance: go-critic v0.15.0 loads all embedded rules on first use.
// Vet starts a separate process for each uncached package, so this startup
// cost can make cold analysis prohibitively expensive on large projects.
package gocritic

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/go-critic/go-critic/checkers"
	critic "github.com/go-critic/go-critic/linter"
	"golang.org/x/tools/go/analysis"
)

// Config customizes the default checker set. Enable adds checkers even when
// their tags exclude them from the defaults; Disable removes checkers. Names
// are case-insensitive. GoVersion, if set, is a version such as "1.24".
// The zero value uses the standard non-experimental, non-opinionated,
// non-performance, non-security checkers and makes no Go version assumptions.
type Config struct {
	Enable    []string
	Disable   []string
	GoVersion string
}

var initEmbeddedRules = sync.OnceValue(checkers.InitEmbeddedRules)

// New constructs an analyzer with independent checker state for each package.
// Embedded rules are registered and checker names validated on first use.
// Each uncached package pays the initialization cost described above.
func New(config Config) (*analysis.Analyzer, error) {
	if config.GoVersion != "" {
		if _, err := critic.ParseGoVersion(config.GoVersion); err != nil {
			return nil, fmt.Errorf("invalid gocritic Go version: %w", err)
		}
	}
	config.Enable = slices.Clone(config.Enable)
	config.Disable = slices.Clone(config.Disable)
	load := sync.OnceValues(config.checkers)
	return &analysis.Analyzer{
		Name: "gocritic",
		Doc:  "reports suspicious Go code using go-critic",
		Run: func(pass *analysis.Pass) (any, error) {
			infos, err := load()
			if err != nil {
				return nil, err
			}
			return nil, run(pass, infos, config.GoVersion)
		},
	}, nil
}

func (config Config) checkers() ([]*critic.CheckerInfo, error) {
	if err := initEmbeddedRules(); err != nil {
		return nil, fmt.Errorf("initialize gocritic embedded rules: %w", err)
	}
	all := critic.GetCheckersInfo()
	selected := make(map[string]bool, len(all))
	for _, info := range all {
		name := strings.ToLower(info.Name)
		selected[name] = !info.HasTag(critic.ExperimentalTag) && !info.HasTag(critic.OpinionatedTag) && !info.HasTag(critic.PerformanceTag) && !info.HasTag(critic.SecurityTag)
	}
	for _, names := range []struct {
		values  []string
		enabled bool
	}{{config.Enable, true}, {config.Disable, false}} {
		for _, name := range names.values {
			key := strings.ToLower(name)
			if _, ok := selected[key]; !ok {
				return nil, fmt.Errorf("unknown gocritic checker %q", name)
			}
			selected[key] = names.enabled
		}
	}
	var infos []*critic.CheckerInfo
	for _, info := range all {
		if selected[strings.ToLower(info.Name)] {
			infos = append(infos, info)
		}
	}
	return infos, nil
}

func run(pass *analysis.Pass, infos []*critic.CheckerInfo, version string) error {
	ctx := critic.NewContext(pass.Fset, pass.TypesSizes)
	if version != "" {
		ctx.SetGoVersion(version)
	}
	ctx.SetPackageInfo(pass.TypesInfo, pass.Pkg)
	for _, info := range infos {
		checker, err := critic.NewChecker(ctx, info)
		if err != nil {
			return fmt.Errorf("initialize gocritic checker %s: %w", info.Name, err)
		}
		for _, file := range pass.Files {
			ctx.SetFileInfo(pass.Fset.Position(file.Pos()).Filename, file)
			for _, warning := range checker.Check(file) {
				diagnostic := analysis.Diagnostic{Pos: warning.Pos, Message: fmt.Sprintf("%s: %s", info.Name, warning.Text)}
				if warning.HasQuickFix() {
					diagnostic.SuggestedFixes = []analysis.SuggestedFix{{Message: "Apply " + info.Name + " suggestion", TextEdits: []analysis.TextEdit{{Pos: warning.Suggestion.From, End: warning.Suggestion.To, NewText: warning.Suggestion.Replacement}}}}
				}
				pass.Report(diagnostic)
			}
		}
	}
	return nil
}
