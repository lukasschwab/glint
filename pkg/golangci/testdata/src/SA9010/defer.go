package sample

func acquire() func() { return func() {} }

func Example() {
	defer acquire() // want "deferred return function not called"
	defer acquire()()
}
