package output

import (
	"strings"
	"testing"
)

func TestMergeAndFormatJSON(t *testing.T) {
	data := []byte(`{"p":{"b":[],"a":{"error":"obsolete"}}}
		{"p":{"a":[]}}`)
	got, err := MergeAndFormatJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{
	"p": {
		"a": [],
		"b": []
	}
}
`
	if string(got) != want {
		t.Fatalf("merged JSON = %q, want %q", got, want)
	}
}

func TestPrintTextOutput(t *testing.T) {
	data := []byte(`{"q":{"a":{"error":"failed"}}}
		{"p":{"b":[{"posn":"a.go:1","message":"last"}],"a":[
			{"posn":"a.go:2","message":"third"},
			{"posn":"a.go:1","message":"second"},
			{"posn":"a.go:1","message":"first","related":[{"posn":"b.go:3","message":"see here"}]}
		]}}`)
	var out strings.Builder
	diagnostics, failures, err := PrintTextOutput(&out, data)
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics != 4 || failures != 1 {
		t.Fatalf("got %d diagnostics and %d analysis errors, want 4 and 1", diagnostics, failures)
	}
	const want = "a.go:1: first\nb.go:3: \tsee here\na.go:1: second\na.go:2: third\na.go:1: last\nq: a: failed\n"
	if out.String() != want {
		t.Fatalf("text output = %q, want %q", out.String(), want)
	}
}
