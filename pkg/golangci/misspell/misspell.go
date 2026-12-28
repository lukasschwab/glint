// Package misspell adapts misspell to go/analysis.
package misspell

import (
	"fmt"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"sync"

	upstream "github.com/golangci/misspell"
	"golang.org/x/tools/go/analysis"
)

// Word represents a custom spelling correction.
type Word struct {
	Typo       string
	Correction string
}

// Config holds misspell's settings. The zero value checks all content in the
// Go source file using a locale-neutral English dictionary.
type Config struct {
	// Locale may be empty, US, or UK.
	Locale string
	// IgnoreRules lists misspelled words to allow (case-insensitive).
	IgnoreRules []string
	// ExtraWords lists custom spelling corrections. Both fields must contain
	// only ASCII letters. Custom corrections replace existing rules.
	ExtraWords []Word
	// CommentsOnly limits analysis to Go comments.
	CommentsOnly bool
}

// New returns a misspell analyzer using the default dictionary.
func New() *analysis.Analyzer {
	return analyzer(upstream.New, false)
}

var wordPattern = regexp.MustCompile(`^[A-Za-z]+$`)

// NewWithConfig returns a misspell analyzer with the specified options.
func NewWithConfig(config Config) (*analysis.Analyzer, error) {
	r := &upstream.Replacer{Replacements: slices.Clone(upstream.DictMain)}
	switch strings.ToUpper(config.Locale) {
	case "":
	case "US":
		r.AddRuleList(upstream.DictAmerican)
	case "UK":
		r.AddRuleList(upstream.DictBritish)
	default:
		return nil, fmt.Errorf("invalid misspell locale %q (want US, UK, or empty)", config.Locale)
	}
	for _, extra := range config.ExtraWords {
		if !wordPattern.MatchString(extra.Typo) || !wordPattern.MatchString(extra.Correction) {
			return nil, fmt.Errorf("invalid misspell correction: %q -> %q (want ASCII letters)", extra.Typo, extra.Correction)
		}
		r.RemoveRule([]string{extra.Typo})
		r.AddRuleList([]string{strings.ToLower(extra.Typo), strings.ToLower(extra.Correction)})
	}
	r.RemoveRule(config.IgnoreRules)
	return analyzer(func() *upstream.Replacer {
		r.Compile()
		return r
	}, config.CommentsOnly), nil
}

func analyzer(build func() *upstream.Replacer, commentsOnly bool) *analysis.Analyzer {
	// Version queries and fact-only runs don't need a compiled dictionary.
	dictionary := sync.OnceValue(build)
	return &analysis.Analyzer{
		Name: "misspell",
		Doc:  "reports commonly misspelled words",
		Run: func(pass *analysis.Pass) (any, error) {
			r := dictionary()
			for _, astFile := range pass.Files {
				f := pass.Fset.File(astFile.Pos())
				data, err := pass.ReadFile(f.Name())
				if err != nil {
					return nil, fmt.Errorf("read %s: %w", f.Name(), err)
				}
				if len(data) != f.Size() {
					return nil, fmt.Errorf("source size mismatch for %s", f.Name())
				}
				source := string(data)
				if !commentsOnly {
					reportSpelling(pass, r, f, 0, source)
					continue
				}
				// Analyze the source text of each comment, not the whole line:
				// a line containing a comment can also contain code or a string.
				// ast.Comment.Text drops carriage returns, so use the actual bytes.
				for _, group := range astFile.Comments {
					for _, comment := range group.List {
						start := f.Offset(comment.Pos())
						text := source[start:]
						if strings.HasPrefix(text, "//") {
							if end := strings.IndexByte(text, '\n'); end >= 0 {
								text = text[:end]
							}
						} else if end := strings.Index(text, "*/"); end >= 0 {
							text = text[:end+2]
						}
						reportSpelling(pass, r, f, start, text)
					}
				}
			}
			return nil, nil
		},
	}
}

func reportSpelling(pass *analysis.Pass, r *upstream.Replacer, f *token.File, base int, text string) {
	_, diffs := r.Replace(text)
	if len(diffs) == 0 {
		return
	}
	// The upstream line number is one-based, but Column is a zero-based byte
	// index into the original line (not a rune index).
	starts := []int{0}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	for _, d := range diffs {
		if d.Line < 1 || d.Line > len(starts) || d.Column < 0 {
			continue
		}
		offset := starts[d.Line-1] + d.Column
		end := offset + len(d.Original)
		if end > len(text) || text[offset:end] != d.Original {
			continue
		}
		pos, endPos := f.Pos(base+offset), f.Pos(base+end)
		message := fmt.Sprintf("%s is a misspelling of %s", d.Original, d.Corrected)
		pass.Report(analysis.Diagnostic{
			Pos:     pos,
			End:     endPos,
			Message: message,
			SuggestedFixes: []analysis.SuggestedFix{{
				Message:   "Correct spelling",
				TextEdits: []analysis.TextEdit{{Pos: pos, End: endPos, NewText: []byte(d.Corrected)}},
			}},
		})
	}
}
