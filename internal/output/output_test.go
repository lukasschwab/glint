package output

import (
	"strings"
	"testing"

	"github.com/peterldowns/testy/assert"
)

func TestMergeAndFormatJSON(t *testing.T) {
	t.Parallel()
	data := []byte(`{"p":{"b":[],"a":{"error":"obsolete"}}}
		{"p":{"a":[]}}`)
	got, err := MergeAndFormatJSON(data)
	assert.NoError(t, err)
	const want = `{
	"p": {
		"a": [],
		"b": []
	}
}
`
	assert.Equal(t, want, string(got))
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
	diagnostics, failures, err := PrintTextOutput(&out, data, false)
	assert.NoError(t, err)
	assert.Equal(t, 4, diagnostics)
	assert.Equal(t, 1, failures)
	const want = "a.go:1: first\nb.go:3: \tsee here\na.go:1: second\na.go:2: third\na.go:1: last\nq: a: failed\n"
	assert.Equal(t, want, out.String())
}

func TestPrintTextOutputWithAnalyzerNames(t *testing.T) {
	t.Parallel()
	data := []byte(`{"p":{
		"printf":[{"posn":"a.go:3:6","message":"bad format"}],
		"SA5009":[{"posn":"a.go:3:6","message":"bad format","related":[{"posn":"b.go:1:1","message":"see here"}]}],
		"other":{"error":"failed"}
	}}`)
	var out strings.Builder
	diagnostics, failures, err := PrintTextOutput(&out, data, true)
	assert.NoError(t, err)
	assert.Equal(t, 2, diagnostics)
	assert.Equal(t, 1, failures)
	const want = "a.go:3:6: bad format (SA5009)\nb.go:1:1: \tsee here\np: other: failed\na.go:3:6: bad format (printf)\n"
	assert.Equal(t, want, out.String())
}
