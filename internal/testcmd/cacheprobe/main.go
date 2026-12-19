// cacheprobe is an integration-test vettool for Glint's cache protocol.
package main

import (
	"encoding/base64"
	"go/ast"
	"go/token"
	"os"
	"path/filepath"

	"github.com/lukasschwab/glint"
	"golang.org/x/tools/go/analysis"
)

type packageFact struct {
	Seen bool
}

func (*packageFact) AFact() {}

var analyzer = &analysis.Analyzer{
	Name:      "cacheprobe",
	Doc:       "reports each diagnostic root and exports a dependency fact",
	FactTypes: []analysis.Fact{new(packageFact)},
	Run: func(pass *analysis.Pass) (any, error) {
		if trace := os.Getenv("CACHEPROBE_TRACE"); trace != "" {
			// Test-only execution marker. It is not an analyzer input and
			// does not affect exported facts or reported diagnostics.
			filename := base64.RawURLEncoding.EncodeToString([]byte(pass.Pkg.Path()))
			if err := os.WriteFile(filepath.Join(trace, filename), nil, 0o600); err != nil {
				return nil, err
			}
		}
		pass.ExportPackageFact(&packageFact{Seen: true})
		if len(pass.Files) > 0 {
			diagnostic := analysis.Diagnostic{
				Pos:     pass.Files[0].Pos(),
				Message: "cache probe for " + pass.Pkg.Path(),
			}
			for _, imported := range pass.Pkg.Imports() {
				var fact packageFact
				if !pass.ImportPackageFact(imported, &fact) || !fact.Seen {
					continue
				}
				if value := imported.Scope().Lookup("Value"); value != nil {
					diagnostic.Related = append(diagnostic.Related, analysis.RelatedInformation{
						Pos:     value.Pos(),
						Message: "dependency fact from " + imported.Path(),
					})
				}
			}
			ast.Inspect(pass.Files[0], func(node ast.Node) bool {
				literal, ok := node.(*ast.BasicLit)
				if !ok || literal.Kind != token.INT || literal.Value != "1" {
					return true
				}
				diagnostic.SuggestedFixes = []analysis.SuggestedFix{{
					Message: "replace benchmark literal",
					TextEdits: []analysis.TextEdit{{
						Pos:     literal.Pos(),
						End:     literal.End(),
						NewText: []byte("2"),
					}},
				}}
				return false
			})
			pass.Report(diagnostic)
		}
		return nil, nil
	},
}

func main() {
	// Both the old wrapper and the inner unitchecker receive a .cfg file.
	if dir := os.Getenv("CACHEPROBE_PROCESSES"); dir != "" && filepath.Ext(os.Args[len(os.Args)-1]) == ".cfg" {
		f, err := os.CreateTemp(dir, "*.cfg")
		if err != nil {
			panic(err)
		}
		if err := f.Close(); err != nil {
			panic(err)
		}
	}
	glint.Main(analyzer)
}
