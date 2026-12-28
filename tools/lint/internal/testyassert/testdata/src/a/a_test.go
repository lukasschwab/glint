package a

import "testing"

func assertions(test *testing.T, err error, ok bool, got, want int) {
	if err != nil { // want "use testy/check.NoError"
		test.Error(err)
	}
	if got != want { // want "use testy/check.Equal"
		test.Errorf("got %d, want %d", got, want)
	}
	if len(test.Name()) != 1 { // want "use testy/assert.Equal"
		test.Fatal("wrong length")
	}
	if !ok { // want "use testy/assert.True"
		test.Fatal("missing entry")
	}
	if ok { // want "use testy/check.False"
		test.Error("unexpected entry")
	}
}

type other struct{}

func (other) Fatal(...any) {}

type number int

func (number) Equal(number) bool { return false }

func ignore(t *testing.T, fake other, err error, a, b *int, x, y number, ok bool) {
	if err != nil {
		fake.Fatal(err)
	}
	if a != b {
		t.Fatal("pointer identity")
	}
	if x != y {
		t.Fatal("custom equality")
	}
	if err != nil && ok {
		t.Fatal(err)
	}
	if err != nil {
		t.Log(err)
		t.Fatal(err)
	}
	if err != nil {
		t.Error(err)
	} else {
		t.Log("ok")
	}
	if failed := !ok; failed {
		t.Error("failed")
	}
	if true {
		t.Fatal("unconditional")
	}
	if ok {
		t.Log("ok")
	} else if err != nil {
		t.Fatal(err)
	}
	t.Fatal("missing prerequisite")
}
