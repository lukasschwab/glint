// Package contextcheck adapts GolangCI-Lint's contextcheck integration.
package contextcheck

import (
	"go/ast"
	"go/token"
	"go/types"

	upstream "github.com/kkHAIKE/contextcheck"
	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/passes/buildssa"
	"golang.org/x/tools/go/analysis/passes/ctrlflow"
	"golang.org/x/tools/go/analysis/passes/inspect"
	"golang.org/x/tools/go/packages"
)

// New returns contextcheck with the prerequisites and package filtering used
// by GolangCI-Lint v2.10.1. packagePath should be the module path being
// analyzed.
func New(packagePath string) *analysis.Analyzer {
	analyzer := upstream.NewAnalyzer(upstream.Configuration{})
	analyzer.Requires = append(analyzer.Requires, ctrlflow.Analyzer, inspect.Analyzer)
	run := upstream.NewRun([]*packages.Package{{PkgPath: packagePath}}, false)
	analyzer.Run = func(pass *analysis.Pass) (any, error) {
		record := nolint.UsageRecorder(pass)
		if record == nil {
			return run(pass)
		}
		// Packages filtered out by upstream (including those without a
		// context import) never export a fact or consume a directive.
		local := *pass
		local.ExportPackageFact = func(fact analysis.Fact) {
			recordDocFlags(pass.ResultOf[buildssa.Analyzer].(*buildssa.SSA), record)
			pass.ExportPackageFact(fact)
		}
		return run(&local)
	}
	return analyzer
}

// Mirror the path to docFlag in contextcheck v1.1.6's checkIsEntry.
// Functions taking or returning a context bypass the doc check; their
// directives can still suppress diagnostics through the ordinary filter.
func recordDocFlags(ssa *buildssa.SSA, record func(token.Pos)) {
	ctx := ssa.Pkg.Prog.ImportedPackage("context").Type("Context").Type()
	ptr := types.NewPointer(ctx)
	hasContext := func(tuple *types.Tuple) bool {
		for v := range tuple.Variables() {
			if types.Identical(v.Type(), ctx) || types.Identical(v.Type(), ptr) {
				return true
			}
		}
		return false
	}
	for _, f := range ssa.SrcFuncs {
		decl, ok := f.Syntax().(*ast.FuncDecl)
		if !ok || decl.Doc == nil || hasContext(f.Signature.Params()) || hasContext(f.Signature.Results()) {
			continue
		}
		for _, comment := range decl.Doc.List {
			record(comment.Pos())
		}
	}
}
