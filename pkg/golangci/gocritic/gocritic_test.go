package gocritic

import (
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestEqualFold(t *testing.T) {
	t.Parallel()
	config := Config{Enable: []string{"equalFold"}}
	analyzer, err := New(config)
	assert.NoError(t, err)
	config.Enable[0] = "missingChecker" // New snapshots settings before lazy initialization.
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"example/example.go": `package example

import "strings"

func equal(a, b string) bool {
	return strings.ToLower(a) == strings.ToLower(b) // want "equalFold: consider replacing with strings.EqualFold"
}
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	for _, name := range []string{"first", "second"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			analysistest.Run(t, dir, analyzer, "example")
		})
	}
}

func TestInvalidConfig(t *testing.T) {
	t.Parallel()
	_, err := New(Config{GoVersion: "bogus"})
	assert.NotNil(t, err)
	for _, config := range []Config{{Enable: []string{"missingChecker"}}, {Disable: []string{"missingChecker"}}} {
		a, err := New(config)
		assert.NoError(t, err)
		_, err = a.Run(&analysis.Pass{})
		assert.NotNil(t, err)
		assert.Equal(t, `unknown gocritic checker "missingChecker"`, err.Error())
	}
}

func TestDefaultAndDisableEqualFold(t *testing.T) {
	t.Parallel()
	for _, config := range []Config{{}, {Enable: []string{"equalFold"}, Disable: []string{"EQUALFOLD"}}} {
		analyzer, err := New(config)
		assert.NoError(t, err)
		dir, cleanup, err := analysistest.WriteFiles(map[string]string{
			"noequal/noequal.go": `package noequal

import "strings"

func equal(a, b string) bool {
	return strings.ToLower(a) == strings.ToLower(b)
}

func redundant(s []int) []int {
	return s[:] // want "unslice: could simplify"
}
`,
		})
		assert.NoError(t, err)
		t.Cleanup(cleanup)
		analysistest.Run(t, dir, analyzer, "noequal")
	}
}
