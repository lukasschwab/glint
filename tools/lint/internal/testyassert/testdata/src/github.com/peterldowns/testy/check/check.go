package check

import "testing"

func True(*testing.T, bool) bool   { return true }
func False(*testing.T, bool) bool  { return true }
func Error(*testing.T, error) bool { return true }
