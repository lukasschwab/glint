package sample

func neverCalled() {} // want "func neverCalled is unused"

func suppressed() {} //nolint:U1000

func Exported[T any]() { used() }
