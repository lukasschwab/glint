package glint

import (
	"flag"
	"io"
	"slices"
	"strconv"

	"golang.org/x/tools/go/analysis"
)

// limitValidation limits the checker to selected analyzer roots before the
// unitchecker applies its own flag filtering. Otherwise, a disabled analyzer
// would still run as a prerequisite of nolintlint. Use only for the actual
// vet configuration invocation, not flag discovery or help.
func limitValidation(analyzers []*analysis.Analyzer, args []string) {
	selected := selectedAnalyzers(analyzers, args)
	// ConfigureAnalyzers appends the checker. Keep its index prerequisite
	// even if none of the diagnostic roots are selected.
	checker := analyzers[len(analyzers)-1]
	roots := slices.DeleteFunc(checker.Requires[1:], func(req *analysis.Analyzer) bool {
		return !selected[checker.Name] || !selected[req.Name]
	})
	checker.Requires = checker.Requires[:1+len(roots)]
}

// selectedAnalyzers mirrors unitchecker's analyzer selection rule: explicit
// true flags select only named analyzers; otherwise false flags exclude them.
// Parse with dummy flag values so analyzer configuration isn't applied twice.
func selectedAnalyzers(analyzers []*analysis.Analyzer, args []string) map[string]bool {
	fs := flag.NewFlagSet("nolintlint", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	explicit := make(map[string]bool)
	for _, a := range analyzers {
		fs.Var(selectionFlag{set: func(value bool) { explicit[a.Name] = value }}, a.Name, "")
		a.Flags.VisitAll(func(f *flag.Flag) {
			isBool, _ := f.Value.(interface{ IsBoolFlag() bool })
			fs.Var(ignoredFlag{isBool != nil && isBool.IsBoolFlag()}, a.Name+"."+f.Name, "")
		})
	}
	// The unitchecker has a few driver flags and legacy vet flag aliases.
	for _, name := range []string{"flags", "json", "fix", "diff", "source", "v", "all"} {
		if fs.Lookup(name) == nil {
			fs.Var(ignoredFlag{true}, name, "")
		}
	}
	for _, name := range []string{"c", "tags", "glint.scope", "V"} {
		if fs.Lookup(name) == nil {
			fs.Var(ignoredFlag{name == "V"}, name, "")
		}
	}
	for old, current := range map[string]string{
		"bool": "bools", "buildtags": "buildtag", "methods": "stdmethods", "rangeloops": "loopclosure",
		"compositewhitelist": "composites.whitelist", "printfuncs": "printf.funcs", "shadowstrict": "shadow.strict",
		"unusedfuncs": "unusedresult.funcs", "unusedstringmethods": "unusedresult.stringmethods",
	} {
		if f := fs.Lookup(current); f != nil && fs.Lookup(old) == nil {
			fs.Var(f.Value, old, "")
		}
	}
	// Invalid arguments are reported by unitchecker itself.
	_ = fs.Parse(args)
	hasTrue := slices.ContainsFunc(analyzers, func(a *analysis.Analyzer) bool { return explicit[a.Name] })
	selected := make(map[string]bool, len(analyzers))
	for _, a := range analyzers {
		value, set := explicit[a.Name]
		selected[a.Name] = value || (!hasTrue && !set)
	}
	return selected
}

type selectionFlag struct{ set func(bool) }

func (f selectionFlag) String() string   { return "true" }
func (f selectionFlag) IsBoolFlag() bool { return true }
func (f selectionFlag) Set(s string) error {
	value, err := strconv.ParseBool(s)
	if err == nil {
		f.set(value)
	}
	return err
}

type ignoredFlag struct{ boolean bool }

func (f ignoredFlag) String() string   { return "" }
func (f ignoredFlag) IsBoolFlag() bool { return f.boolean }
func (f ignoredFlag) Set(string) error { return nil }
