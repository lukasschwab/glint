package repeats

func e() string       { return "repeat" }   // want `string "repeat" has 3 occurrences, make it a constant`
func f() string       { return "existing" } // want `string "existing" has 3 occurrences, use existing constant Existing`
func short() []string { return []string{"no", "no", "no"} }
