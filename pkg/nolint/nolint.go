// Package nolint filters diagnostics selected by source comments.
//
// Directives name individual analyzers, for example //nolint:printf for
// vet's printf check or //nolint:SA5009 for Staticcheck's format check.
package nolint

import (
	"go/ast"
	"go/token"
	"slices"
	"strings"
	"sync/atomic"

	"golang.org/x/tools/go/analysis"
)

// Wrap a.Run so directives filter only diagnostics reported by a. The analyzer
// still receives the original Pass, including every file, result, and fact.
func Wrap(a *analysis.Analyzer) {
	run := a.Run
	a.Run = func(pass *analysis.Pass) (any, error) {
		index := newIndex(pass.Files, pass.Fset, a.Name)
		report := pass.Report
		pass.Report = func(diagnostic analysis.Diagnostic) {
			if !index.suppresses(diagnostic.Pos) {
				report(diagnostic)
			}
		}
		defer func() { pass.Report = report }()
		return run(pass)
	}
}

type directiveIndex struct {
	files    []fileDirectives
	fset     *token.FileSet
	analyzer string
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
	line   lineRange
	scopes []tokenRange
	names  []string
	used   map[string]*atomic.Bool // non-nil only with linting enabled
}

func newIndex(files []*ast.File, fset *token.FileSet, analyzer string) directiveIndex {
	index := buildIndex(files, fset, analyzer, nil)
	index.analyzer = analyzer
	return index
}

func buildIndex(files []*ast.File, fset *token.FileSet, analyzer string, lint *lintIndex) directiveIndex {
	index := directiveIndex{files: make([]fileDirectives, 0, len(files)), fset: fset}
	for _, file := range files {
		entry := fileDirectives{tokenFile: fset.File(file.Pos())}
		var directives []matchedDirective
		for _, group := range file.Comments {
			for _, comment := range group.List {
				var names []string
				var used map[string]*atomic.Bool
				if lint != nil {
					names, used = lint.add(comment)
				} else if suppressesAnalyzer(comment.Text, analyzer) {
					names = []string{analyzer}
				}
				if len(names) == 0 {
					continue
				}
				directives = append(directives, matchedDirective{group, comment})
				entry.directives = append(entry.directives, indexedDirective{names: names, used: used})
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

func (index directiveIndex) suppresses(pos token.Pos) bool {
	return index.matches(pos, index.analyzer)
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

// directiveNames implements the original suppression grammar. In particular,
// malformed lists and bare directives do not suppress any diagnostics.
func directiveNames(comment string) ([]string, bool) {
	directive, ok := strings.CutPrefix(comment, "//nolint:")
	if !ok {
		return nil, false
	}
	directive, _, _ = strings.Cut(strings.TrimSpace(directive), "//")
	var names []string
	for name := range strings.SplitSeq(directive, ",") {
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, " \t") {
			return nil, false
		}
		names = append(names, name)
	}
	return names, true
}

func suppressesAnalyzer(comment, analyzer string) bool {
	names, ok := directiveNames(comment)
	return ok && slices.Contains(names, analyzer)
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
