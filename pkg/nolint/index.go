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

// Directives shares a single index prerequisite across an analyzer suite.
// Its results, including usage records, are local to each analyzed package.
type Directives struct {
	indexer    *analysis.Analyzer
	trackUsage bool
}

// New creates a directive indexer. Configure the suite before running it.
func New() *Directives {
	d := new(Directives)
	d.indexer = &analysis.Analyzer{
		Name: "nolintindex", Doc: "index nolint directives", RunDespiteErrors: true,
		ResultType: reflect.TypeFor[*directiveIndex](),
		Run:        func(pass *analysis.Pass) (any, error) { return buildIndex(pass.Files, pass.Fset, d.trackUsage), nil },
	}
	return d
}

func (d *Directives) index(pass *analysis.Pass) *directiveIndex {
	return pass.ResultOf[d.indexer].(*directiveIndex)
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
		var docs map[*ast.CommentGroup]bool
		for _, group := range file.Comments {
			for _, comment := range group.List {
				text := comment.Text
				// gofmt treats //nolint:U1000 as prose in doc comments
				// because the first character after the colon is uppercase.
				if names, ok := strings.CutPrefix(text, "// nolint:"); ok && token.IsExported(strings.TrimSpace(names)) {
					if docs == nil {
						docs = docComments(file)
					}
					if docs[group] {
						text = "//nolint:" + names
					}
				}
				d, ok := parseDirective(text)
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

func docComments(file *ast.File) map[*ast.CommentGroup]bool {
	docs := make(map[*ast.CommentGroup]bool)
	for node := range ast.Preorder(file) {
		switch n := node.(type) {
		case *ast.File:
			docs[n.Doc] = true
		case *ast.FuncDecl:
			docs[n.Doc] = true
		case *ast.GenDecl:
			docs[n.Doc] = true
		case *ast.ImportSpec:
			docs[n.Doc] = true
		case *ast.ValueSpec:
			docs[n.Doc] = true
		case *ast.TypeSpec:
			docs[n.Doc] = true
		case *ast.Field:
			docs[n.Doc] = true
		}
	}
	return docs
}

func (index directiveIndex) matches(pos token.Pos, analyzer string) bool {
	if !pos.IsValid() || len(index.files) == 0 {
		return false
	}
	// Resolve the finding, not the directives: a comment in generated code
	// must not become a suppression in the source named by //line.
	location := index.fset.Position(pos)
	for _, entry := range index.files {
		file := entry.tokenFile
		line := location.Line
		if file.Name() != location.Filename || line < 1 || line > file.LineCount() {
			continue
		}
		matched := false
		for _, directive := range entry.directives {
			if !slices.Contains(directive.names, analyzer) {
				continue
			}
			if directive.line.start <= line && line <= directive.line.end ||
				slices.ContainsFunc(directive.scopes, func(scope tokenRange) bool {
					return scope.contains(file, location)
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

func (scope tokenRange) contains(file *token.File, location token.Position) bool {
	// A //line directive without a column identifies the whole line.
	if location.Column == 0 {
		return file.PositionFor(scope.start, false).Line <= location.Line &&
			location.Line <= file.PositionFor(scope.end, false).Line
	}
	pos := file.LineStart(location.Line) + token.Pos(location.Column-1)
	return scope.start <= pos && pos <= scope.end && file.PositionFor(pos, false).Line == location.Line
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
