package main

import (
	"testing"

	"github.com/peterldowns/testy/assert"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestEnvironmentRestrictions(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"config/config.go": `package config
import system "os"
var value = system.Getenv("K") // want "inject configuration"
var other, ok = system.LookupEnv("V") // want "inject configuration"
`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, environmentRestrictions(), "config")
}

func TestTestRestrictions(t *testing.T) {
	dir, cleanup, err := analysistest.WriteFiles(map[string]string{
		"probe/probe.go": `package probe
import ("os/exec"; "testing")
func production(t *testing.T) {
	_ = exec.Command("go")
	t.Setenv("K", "V")
}`,
		"probe/probe_test.go": `package probe
import ("context"; runner "os/exec"; "testing")
type fake struct{}
func (fake) Chdir(string) {}
func helper(test *testing.T, tb testing.TB) {
	_ = runner.Command("go") // want "inject a command runner"
	_ = runner.CommandContext(context.Background(), "go") // want "inject a command runner"
	test.Setenv("K", "V") // want "avoid changing process-wide state"
	test.Chdir(".") // want "avoid changing process-wide state"
	tb.Chdir(".") // want "avoid changing process-wide state"
	fake{}.Chdir(".")
}`,
	})
	assert.NoError(t, err)
	t.Cleanup(cleanup)
	analysistest.Run(t, dir, testRestrictions(), "probe")
}
