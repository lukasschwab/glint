package glint

import (
	"testing"

	"github.com/peterldowns/testy/assert"
	"github.com/peterldowns/testy/check"
)

func TestTestFlagDoesNotSelectTestsAnalyzer(t *testing.T) {
	t.Parallel()

	for _, flag := range []string{"-test", "-test=true"} {
		t.Logf("parseUserOptions(%q)", flag)
		options, err := parseUserOptions([]string{flag, "./..."})
		assert.NoError(t, err)
		assert.NotIn(t, "-tests=true", options.args)
		assert.Equal(t, []string{"./..."}, options.args)
	}
}

func TestTrimpathPassesThroughToGo(t *testing.T) {
	t.Parallel()
	for _, flag := range []string{"-trimpath", "-trimpath=true", "-trimpath=false"} {
		args := []string{flag, "./..."}
		options, err := parseUserOptions(args)
		if check.NoError(t, err) {
			check.Equal(t, args, options.args)
		}
	}
}

func TestTestFalseIsRejected(t *testing.T) {
	t.Parallel()

	_, err := parseUserOptions([]string{"-test=false", "./..."})
	assert.Error(t, err)
	assertContains(t, "not supported", err.Error())
}
