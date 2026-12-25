// Package unused adapts Staticcheck's U1000 for use with Glint.
package unused

import (
	"go/token"

	"golang.org/x/tools/go/analysis"
	"honnef.co/go/tools/unused"
)

// Analyzer returns a fresh U1000 adapter.
// Staticcheck's U1000 returns a graph result for its driver to report.
// Keep its name and result contract, but report through the analysis pass
// so unitchecker and Glint's directive handling see the diagnostics.
func Analyzer() *analysis.Analyzer {
	a := *unused.Analyzer.Analyzer
	run := a.Run
	a.Run = func(pass *analysis.Pass) (any, error) {
		result, err := run(pass)
		if err != nil {
			return nil, err
		}
		reportUnused(pass, result.(unused.Result))
		return result, nil
	}
	return &a
}

func reportUnused(pass *analysis.Pass, result unused.Result) {
	if len(result.Unused) == 0 {
		return
	}
	files := make(map[string]*token.File, len(pass.Files))
	for _, syntax := range pass.Files {
		file := pass.Fset.File(syntax.Pos())
		files[file.Name()] = file
	}

	// As in golangci-lint, suppress objects also classified as used.
	type key struct {
		file string
		line int
		name string
	}
	identity := func(obj unused.Object) key {
		return key{obj.Position.Filename, obj.Position.Line, obj.Name}
	}
	used := make(map[key]bool, len(result.Used))
	for _, obj := range result.Used {
		used[identity(obj)] = true
	}
	for _, obj := range result.Unused {
		if obj.Kind == "type param" || used[identity(obj)] {
			continue
		}
		if file := files[obj.Position.Filename]; file != nil {
			pass.Reportf(file.Pos(obj.Position.Offset), "%s %s is unused", obj.Kind, obj.Name)
		}
	}
}
