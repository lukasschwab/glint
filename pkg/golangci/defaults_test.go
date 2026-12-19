package golangci

import (
	"embed"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/lukasschwab/glint/internal/testfixture"
	"github.com/lukasschwab/glint/pkg/nolint"
	"golang.org/x/tools/go/analysis/analysistest"
)

//go:embed testdata/src
var fixtures embed.FS

func TestDefaultDiagnostics(t *testing.T) {
	dir := testfixture.Dir(t, fixtures)
	for _, a := range DefaultAnalyzers() {
		switch a.Name {
		case "U1000", "SA9010", "inline", "errcheck":
			t.Run(a.Name, func(t *testing.T) {
				check := *a
				nolint.Wrap(&check)
				analysistest.Run(t, dir, &check, a.Name)
			})
		}
	}
}

//go:embed testdata/default_analyzers.txt
var defaultAnalyzerNames string

// Pin golangci-lint v2.16.0's defaults for modern Go modules, using the
// upstream name U1000 for its unused linter.
func TestDefaultAnalyzerNames(t *testing.T) {
	want := strings.Fields(defaultAnalyzerNames)
	var got []string
	for _, analyzer := range DefaultAnalyzers() {
		got = append(got, analyzer.Name)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("default analyzer names changed:\ngot  %v\nwant %v", got, want)
	}
}

func TestDefaultAnalyzersCoverGolangCIDefaultFamilies(t *testing.T) {
	want := map[string]bool{
		"hostport":  true,
		"waitgroup": true,
		"inline":    true,
		"SA9010":    true,
	}
	for i := 1; i <= 12; i++ {
		want[fmt.Sprintf("QF%04d", 1000+i)] = true
	}
	for _, name := range []string{
		"ST1001", "ST1005", "ST1006", "ST1008", "ST1011", "ST1012",
		"ST1013", "ST1015", "ST1017", "ST1018", "ST1019", "ST1023",
	} {
		want[name] = true
	}

	seen := make(map[string]bool)
	for _, analyzer := range DefaultAnalyzers() {
		if seen[analyzer.Name] {
			t.Errorf("duplicate analyzer %q", analyzer.Name)
		}
		seen[analyzer.Name] = true
	}

	for name := range want {
		if !seen[name] {
			t.Errorf("default analyzers do not include %q", name)
		}
	}
	for name := range golangciDisabledStyleAnalyzers {
		if seen[name] {
			t.Errorf("default analyzers unexpectedly include %q", name)
		}
	}
	for _, name := range []string{"loopclosure", "scannererr", "sqlrowserr", "SA5011"} {
		if seen[name] {
			t.Errorf("default analyzers unexpectedly include %q", name)
		}
	}

	if got, want := len(seen), 192; got != want {
		t.Errorf("got %d default analyzers, want %d", got, want)
	}
}
