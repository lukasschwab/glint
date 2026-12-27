package nolint

import (
	"go/ast"
	"go/token"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"

	"golang.org/x/tools/go/analysis"
)

// LintConfig configures the optional nolintlint analyzer.
type LintConfig struct {
	RequireSpecific    bool
	RequireExplanation bool
	AllowNoExplanation []string
	AllowUnused        bool
}

type lintDirective struct {
	pos         token.Pos
	names       []string
	used        map[string]*atomic.Bool
	explanation string
	malformed   bool
}

type lintIndex struct {
	index      directiveIndex
	directives []lintDirective
}

// add recognizes potentially malformed directives for linting, but only
// returns names that the original suppression grammar would have accepted.
func (l *lintIndex) add(comment *ast.Comment) ([]string, map[string]*atomic.Bool) {
	text, line := strings.CutPrefix(comment.Text, "//")
	if !line {
		return nil, nil
	}
	body, ok := strings.CutPrefix(strings.TrimSpace(text), "nolint")
	if !ok || (body != "" && !strings.ContainsAny(body[:1], ": \t/")) {
		return nil, nil
	}
	body = strings.TrimSpace(body)
	list, explanation, _ := strings.Cut(body, "//")
	list = strings.TrimSpace(list)
	// Avoid interpreting ordinary comments discussing nolint as directives.
	if text != strings.TrimLeft(text, " \t") && list != "" && !strings.HasPrefix(list, ":") {
		return nil, nil
	}
	d := lintDirective{pos: comment.Pos(), explanation: strings.TrimSpace(explanation)}
	names, valid := directiveNames(comment.Text)
	if list == "" {
		d.malformed = !strings.HasPrefix(text, "nolint")
	} else {
		d.malformed = !valid
	}
	if valid {
		d.used = make(map[string]*atomic.Bool, len(names))
		for _, name := range names {
			if !token.IsIdentifier(name) || d.used[name] != nil {
				d.malformed = true
			}
			if d.used[name] == nil {
				d.used[name] = new(atomic.Bool)
				d.names = append(d.names, name)
			}
		}
	}
	l.directives = append(l.directives, d)
	return d.names, d.used
}

// EnableLint installs a package-local shared suppression index on the given
// analyzers and appends a directive checker. The analyzers themselves retain
// their identities, flags, results, and fact types. Call during setup, before
// running the analyzers; do not enable the same analyzer more than once.
func EnableLint(analyzers []*analysis.Analyzer, cfg LintConfig) []*analysis.Analyzer {
	cfg.AllowNoExplanation = slices.Clone(cfg.AllowNoExplanation)
	indexer := &analysis.Analyzer{
		Name: "nolintindex", Doc: "index nolint directives",
		ResultType: indexType(),
		Run: func(pass *analysis.Pass) (any, error) {
			l := new(lintIndex)
			l.index = buildIndex(pass.Files, pass.Fset, "", l)
			return l, nil
		},
	}
	known := make(map[string]bool, len(analyzers))
	for _, a := range analyzers {
		known[a.Name] = true
		a.Requires = append(slices.Clone(a.Requires), indexer)
		run := a.Run
		a.Run = func(pass *analysis.Pass) (any, error) {
			index := pass.ResultOf[indexer].(*lintIndex).index
			report := pass.Report
			pass.Report = func(d analysis.Diagnostic) {
				if !index.matches(d.Pos, a.Name) {
					report(d)
				}
			}
			defer func() { pass.Report = report }()
			return run(pass)
		}
	}
	lint := &analysis.Analyzer{
		Name: "nolintlint", Doc: "check nolint directives",
		Requires: []*analysis.Analyzer{indexer},
	}
	if !cfg.AllowUnused {
		lint.Requires = append(lint.Requires, analyzers...)
	}
	lint.Run = func(pass *analysis.Pass) (any, error) {
		l := pass.ResultOf[indexer].(*lintIndex)
		active := make(map[string]bool)
		for _, a := range lint.Requires[1:] {
			active[a.Name] = true
		}
		// The checker itself is not suppressible, avoiding a circular
		// definition of whether its own unused suppression was used.
		for _, d := range l.directives {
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
		return nil, nil
	}
	return append(slices.Clone(analyzers), lint)
}

func explanationExempt(cfg LintConfig, names []string) bool {
	return len(names) > 0 && !slices.ContainsFunc(names, func(name string) bool {
		return !slices.Contains(cfg.AllowNoExplanation, name)
	})
}

func sharedIndex(a *analysis.Analyzer) bool {
	return slices.ContainsFunc(a.Requires, func(req *analysis.Analyzer) bool {
		return req.ResultType == indexType()
	})
}

// WrapAll installs ordinary nolint filtering on analyzer roots that have not
// already been configured by EnableLint.
func WrapAll(analyzers []*analysis.Analyzer) {
	for _, a := range analyzers {
		if !sharedIndex(a) {
			Wrap(a)
		}
	}
}

func indexType() reflect.Type { return reflect.TypeFor[*lintIndex]() }
