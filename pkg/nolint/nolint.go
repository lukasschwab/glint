// Package nolint filters diagnostics selected by source comments.
//
// Directives name individual analyzers, for example //nolint:printf for
// vet's printf check or //nolint:SA5009 for Staticcheck's format check.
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

// Wrap a.Run so directives filter only diagnostics reported by a. The analyzer
// still receives the original Pass, including every file, result, and fact.
func Wrap(a *analysis.Analyzer) {
	wrap(a, func(pass *analysis.Pass) *directiveIndex {
		return buildIndex(pass.Files, pass.Fset, false)
	})
}

// AttenuateAnalyzers installs suppression on all roots, sharing one index per
// package. If validation is non-nil, it also appends a nolintlint analyzer.
// It modifies the analyzers in place. Drivers should call it once, not in
// combination with Wrap. glint.Main and glint.MainWithOptions do this for you.
func AttenuateAnalyzers(roots []*analysis.Analyzer, validation *Validation) []*analysis.Analyzer {
	track := validation != nil && !validation.AllowUnused
	indexer := &analysis.Analyzer{
		Name: "nolintindex", Doc: "index nolint directives", RunDespiteErrors: true,
		ResultType: reflect.TypeFor[*directiveIndex](),
		Run: func(pass *analysis.Pass) (any, error) {
			return buildIndex(pass.Files, pass.Fset, track), nil
		},
	}
	for _, a := range roots {
		a.Requires = append(slices.Clone(a.Requires), indexer)
		wrap(a, func(pass *analysis.Pass) *directiveIndex { return pass.ResultOf[indexer].(*directiveIndex) })
	}
	if validation == nil {
		return roots
	}
	return append(slices.Clone(roots), validation.checker(indexer, roots))
}

func wrap(a *analysis.Analyzer, indexFor func(*analysis.Pass) *directiveIndex) {
	run := a.Run
	a.Run = func(pass *analysis.Pass) (any, error) {
		index := indexFor(pass)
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

type directiveIndex struct {
	files []fileDirectives
	fset  *token.FileSet
}

type fileDirectives struct {
	tokenFile  *token.File
	directives []indexedDirective
}

type lineRange struct {
	start int
	end   int
}

type tokenRange struct {
	start token.Pos
	end   token.Pos
}

// indexedDirective retains its own scope rather than merging overlapping
// scopes, so every matching directive/name can be credited with suppression.
type indexedDirective struct {
	pos         token.Pos
	line        lineRange
	scopes      []tokenRange
	names       []string
	explanation string
	malformed   bool
	used        map[string]*atomic.Bool // allocated only when checking usage
}

func buildIndex(files []*ast.File, fset *token.FileSet, track bool) *directiveIndex {
	index := &directiveIndex{fset: fset}
	for _, file := range files {
		entry := fileDirectives{tokenFile: fset.File(file.Pos())}
		var directives []matchedDirective
		for _, group := range file.Comments {
			for _, comment := range group.List {
				d, ok := parseDirective(comment.Text)
				if !ok {
					continue
				}
				d.pos = comment.Pos()
				if track && len(d.names) > 0 {
					d.used = make(map[string]*atomic.Bool, len(d.names))
					for _, name := range d.names {
						d.used[name] = new(atomic.Bool)
					}
				}
				directives = append(directives, matchedDirective{group, comment})
				entry.directives = append(entry.directives, d)
			}
		}
		if len(directives) == 0 {
			continue
		}
		codePositions, attached := indexNodes(file, fset, directives)
		for i, directive := range directives {
			groupStart := fset.PositionFor(directive.group.Pos(), false).Line
			groupEnd := fset.PositionFor(directive.group.End(), false).Line
			entry.directives[i].line = lineRange{groupStart, groupEnd}

			commentLine := fset.PositionFor(directive.comment.Pos(), false).Line
			if position, ok := codePositions[commentLine]; ok && position <= directive.comment.Pos() {
				continue
			}
			entry.directives[i].scopes = attached[directive.group]
		}
		index.files = append(index.files, entry)
	}
	return index
}

func (index directiveIndex) matches(pos token.Pos, analyzer string) bool {
	if !pos.IsValid() {
		return false
	}
	for _, entry := range index.files {
		if pos < token.Pos(entry.tokenFile.Base()) || pos > token.Pos(entry.tokenFile.Base()+entry.tokenFile.Size()) {
			continue
		}
		line := index.fset.PositionFor(pos, false).Line
		matched := false
		for _, directive := range entry.directives {
			if !slices.Contains(directive.names, analyzer) {
				continue
			}
			if directive.line.start <= line && line <= directive.line.end ||
				slices.ContainsFunc(directive.scopes, func(scope tokenRange) bool {
					return scope.start <= pos && pos <= scope.end
				}) {
				if used := directive.used[analyzer]; used != nil {
					used.Store(true)
				}
				matched = true
				if directive.used == nil {
					return true
				}
			}
		}
		return matched
	}
	return false
}

type matchedDirective struct {
	group   *ast.CommentGroup
	comment *ast.Comment
}

// Keep syntax errors separate from suppression eligibility. For example,
// repeated names still suppress findings under the original grammar.
func parseDirective(text string) (indexedDirective, bool) {
	var d indexedDirective
	raw, line := strings.CutPrefix(text, "//")
	if !line {
		return d, false
	}
	body, ok := strings.CutPrefix(strings.TrimSpace(raw), "nolint")
	if !ok || (body != "" && !strings.ContainsAny(body[:1], ": \t/")) {
		return d, false
	}
	list, explanation, _ := strings.Cut(body, "//")
	d.explanation = strings.TrimSpace(explanation)
	if !strings.HasPrefix(text, "//nolint:") {
		// Ignore ordinary prose such as "// nolint directives ...".
		list = strings.TrimSpace(list)
		spaced := !strings.HasPrefix(raw, "nolint")
		if spaced && list != "" && !strings.HasPrefix(list, ":") {
			return d, false
		}
		d.malformed = spaced || list != ""
		return d, true
	}
	for name := range strings.SplitSeq(list[1:], ",") {
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, " \t") {
			d.names = nil
			d.malformed = true
			return d, true
		}
		if slices.Contains(d.names, name) {
			d.malformed = true
			continue
		}
		if !token.IsIdentifier(name) {
			d.malformed = true
		}
		d.names = append(d.names, name)
	}
	return d, true
}

type attachmentPoint struct {
	line   int
	column int
}

func indexNodes(file *ast.File, fset *token.FileSet, directives []matchedDirective) (map[int]token.Pos, map[*ast.CommentGroup][]tokenRange) {
	groups := make(map[attachmentPoint][]*ast.CommentGroup)
	seen := make(map[*ast.CommentGroup]bool)
	for _, directive := range directives {
		if seen[directive.group] {
			continue
		}
		seen[directive.group] = true
		start := fset.PositionFor(directive.group.Pos(), false)
		end := fset.PositionFor(directive.group.End(), false)
		point := attachmentPoint{line: end.Line + 1, column: start.Column}
		groups[point] = append(groups[point], directive.group)
	}

	positions := make(map[int]token.Pos)
	tokenFile := fset.File(file.Pos())
	attached := make(map[*ast.CommentGroup][]tokenRange)
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			return true
		}
		switch node.(type) {
		case *ast.CommentGroup, *ast.Comment:
			return false
		}

		start := fset.PositionFor(node.Pos(), false)
		for _, group := range groups[attachmentPoint{line: start.Line, column: start.Column}] {
			if node == file {
				attached[group] = append(attached[group], tokenRange{
					start: token.Pos(tokenFile.Base()),
					end:   token.Pos(tokenFile.Base() + tokenFile.Size()),
				})
			} else {
				attached[group] = append(attached[group], tokenRange{node.Pos(), node.End()})
			}
		}
		if node == file {
			return true
		}

		if node.Pos() > positions[start.Line] {
			positions[start.Line] = node.Pos()
		}
		end := node.End()
		line := fset.PositionFor(end, false).Line
		if end > positions[line] {
			positions[line] = end
		}
		return true
	})
	return positions, attached
}
