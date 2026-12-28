package output

import (
	"strings"
	"testing"

	"github.com/peterldowns/testy/assert"
)

func TestPrintJSONOutput(t *testing.T) {
	t.Parallel()
	data := []byte(`{"p":{"b":[],"a":{"error":"obsolete"}}}
		{"p":{"a":[{"message":"finding","suggested_fixes":[]}]}}`)
	var out strings.Builder
	diagnostics, failures, err := PrintJSONOutput(&out, data)
	assert.NoError(t, err)
	assert.Equal(t, 1, diagnostics)
	assert.Equal(t, 0, failures)
	const want = `{
	"p": {
		"a": [
			{
				"message": "finding",
				"suggested_fixes": []
			}
		],
		"b": []
	}
}
`
	assert.Equal(t, want, out.String())
}

func TestPrintTextOutput(t *testing.T) {
	t.Parallel()
	data := []byte(`{"q":{"a":{"error":"failed"}}}
		{"p":{"b":[{"posn":"a.go:1","message":"last"}],"a":[
			{"posn":"a.go:2","message":"third"},
			{"posn":"a.go:1","message":"second"},
			{"posn":"a.go:1","message":"first","related":[{"posn":"b.go:3","message":"see here"}]}
		]}}`)
	var out strings.Builder
	diagnostics, failures, err := PrintTextOutput(&out, data)
	assert.NoError(t, err)
	assert.Equal(t, 4, diagnostics)
	assert.Equal(t, 1, failures)
	const want = "a.go:1: first (a)\nb.go:3: \tsee here\na.go:1: second (a)\na.go:2: third (a)\na.go:1: last (b)\nq: a: failed\n"
	assert.Equal(t, want, out.String())
}
