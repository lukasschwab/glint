package example

import (
	"path/filepath"

	at "golang.org/x/tools/go/analysis/analysistest"
)

func examples(t, a any, root string) {
	_ = at.TestData()                // want "replace analysistest.TestData"
	at.Run(t, at.TestData(), a, "p") // want "replace analysistest.TestData"
	at.Run(t, "testdata", a, "p")    // want "embed relative fixture"
	const data = "../" + "fixtures"
	at.RunWithSuggestedFixes(t, data, a, "p")           // want "embed relative fixture"
	at.Run(t, filepath.Join("testdata", "src"), a, "p") // want "embed relative fixture"

	dir, _, _ := at.WriteFiles(nil)
	at.Run(t, dir, a, "testdata")
	at.RunWithSuggestedFixes(t, filepath.Join(root, "testdata"), a, "p")
	at.Run(t, root, a, "./...")

	var analysistest interface {
		TestData() string
		Run(any, string, any)
	}
	_ = analysistest.TestData()
	analysistest.Run(t, "testdata", a)
}
