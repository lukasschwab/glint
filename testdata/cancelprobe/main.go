// cancelprobe is an integration-test vettool for Glint's cancellation handling.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lukasschwab/glint"
	"golang.org/x/tools/go/analysis"
)

var analyzer = &analysis.Analyzer{
	Name: "cancelprobe",
	Doc:  "reports each package and optionally stalls to create a cancellation window",
	Run: func(pass *analysis.Pass) (any, error) {
		if marker := os.Getenv("CANCELPROBE_STARTED"); marker != "" {
			// Test-only execution marker: record which vettool process
			// analyzed this package before the test signals Glint.
			file, err := os.OpenFile(marker, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, err
			}
			_, writeErr := fmt.Fprintf(file, "%d %s\n", os.Getpid(), pass.Pkg.Path())
			if err := file.Close(); writeErr == nil {
				writeErr = err
			}
			if writeErr != nil {
				return nil, writeErr
			}
		}
		if len(pass.Files) > 0 {
			pass.Reportf(pass.Files[0].Pos(), "cancel probe for %s", pass.Pkg.Path())
		}
		if sleep := os.Getenv("CANCELPROBE_SLEEP"); sleep != "" && strings.HasSuffix(pass.Pkg.Path(), "/slow") {
			delay, err := time.ParseDuration(sleep)
			if err != nil {
				return nil, err
			}
			time.Sleep(delay)
		}
		return nil, nil
	},
}

func main() {
	glint.Main(analyzer)
}
