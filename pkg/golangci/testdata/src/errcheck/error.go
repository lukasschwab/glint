package sample

func fail() error { return nil }

func Example() {
	fail() // want "unchecked error"
}
