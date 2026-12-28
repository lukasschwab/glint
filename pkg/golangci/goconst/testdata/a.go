package repeats

const Existing = "existing"

//line logical.go:100:1
func a() string      { return "existing" } // want `string "existing" has 3 occurrences, use existing constant Existing`
func b() string      { return "existing" }
func c() string      { return "repeat" } // want `string "repeat" has 3 occurrences, make it a constant`
func d() string      { return "repeat" }
func unique() string { return "unique" }
func call(s string)  {}
func ignored() {
	call("ignored")
	call("ignored")
	call("ignored")
}
