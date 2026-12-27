package nolint

import (
	"slices"

	"golang.org/x/tools/go/analysis"
)

// Validation configures the optional nolintlint analyzer. The zero value
// reports malformed directives and unused individual names.
type Validation struct {
	RequireSpecific    bool     // require explicit analyzer names
	RequireExplanation bool     // require a nonblank trailing explanation
	AllowNoExplanation []string // exempt a directive if all its names are listed
	AllowUnused        bool     // skip usage tracking and unused-name diagnostics
}

func (cfg Validation) checker(indexer *analysis.Analyzer, analyzers []*analysis.Analyzer) *analysis.Analyzer {
	cfg.AllowNoExplanation = slices.Clone(cfg.AllowNoExplanation)
	known := make(map[string]bool, len(analyzers))
	for _, a := range analyzers {
		known[a.Name] = true
	}
	lint := &analysis.Analyzer{
		Name: "nolintlint", Doc: "check nolint directives",
		Requires: []*analysis.Analyzer{indexer},
	}
	if !cfg.AllowUnused {
		lint.Requires = append(lint.Requires, analyzers...)
	}
	lint.Run = func(pass *analysis.Pass) (any, error) {
		l := pass.ResultOf[indexer].(*directiveIndex)
		active := make(map[string]bool)
		for _, a := range lint.Requires[1:] {
			active[a.Name] = true
		}
		// The checker itself is not suppressible, avoiding a circular
		// definition of whether its own unused suppression was used.
		for _, file := range l.files {
			for _, d := range file.directives {
				if d.malformed {
					pass.Reportf(d.pos, "malformed nolint directive")
					continue
				}
				if len(d.names) == 0 && cfg.RequireSpecific {
					pass.Reportf(d.pos, "nolint directive must specify an analyzer")
				}
				if cfg.RequireExplanation && d.explanation == "" && !explanationExempt(cfg, d.names) {
					pass.Reportf(d.pos, "nolint directive requires an explanation")
				}
				if !cfg.AllowUnused {
					for _, name := range d.names {
						if (!known[name] || active[name]) && !d.used[name].Load() {
							pass.Reportf(d.pos, "unused nolint directive for %s", name)
						}
					}
				}
			}
		}
		return nil, nil
	}
	return lint
}

func explanationExempt(cfg Validation, names []string) bool {
	return len(names) > 0 && !slices.ContainsFunc(names, func(name string) bool {
		return !slices.Contains(cfg.AllowNoExplanation, name)
	})
}
