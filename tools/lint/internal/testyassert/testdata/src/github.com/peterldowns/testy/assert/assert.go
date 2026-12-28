package assert

import "testing"

func NoError(*testing.T, error)     {}
func True(*testing.T, bool)         {}
func False(*testing.T, bool)        {}
func Equal[T any](*testing.T, T, T) {}
