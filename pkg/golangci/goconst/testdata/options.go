package options

const First = "duplicate"
const Second = "duplicate" // want `constant with value "duplicate" duplicates First`

func a() string { return "repeat" } // want `string "repeat" has 2 occurrences, make it a constant`
func b() string { return "repeat" }
func c() string { return "ignored" }
func d() string { return "ignored" }
