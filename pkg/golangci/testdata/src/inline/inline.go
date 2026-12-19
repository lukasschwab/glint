package sample

//go:fix inline
func Double(x int) int { return x + x } // want Double:"goFixInline"

func Example() {
	_ = Double(1) // want "should be inlined"
}
