package a

import "testing"

func helper(t *testing.T, err error) {
	if err != nil {
		t.Fatal(err)
	}
}
