package a

import (
	"testing"

	must "github.com/peterldowns/testy/assert"
)

func fixes(test *testing.T, err error) {
	must.NoError(test, err)
	// want +1 "use testy/assert.NoError"
	if err != nil {
		test.Fatal(err)
	}
	if err != nil { // want "use testy/assert.NoError"
		// useful context
		test.Fatal(err)
	}
	if err != nil { // want "use testy/assert.NoError"
		test.Fatalf("failed: %v", err)
	}
	must := 42
	_ = must
	// want +1 "use testy/assert.NoError"
	if err != nil {
		test.Fatal(err)
	}
}
