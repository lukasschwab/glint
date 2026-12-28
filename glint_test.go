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

func TestShowAnalyzerFlag(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		flags []string
		want  bool
	}{
		{nil, false},
		{[]string{"-show-analyzer"}, true},
		{[]string{"-show-analyzer=true"}, true},
		{[]string{"-show-analyzer", "-show-analyzer=false"}, false},
	} {
		options, err := parseUserOptions(append(tc.flags, "./..."))
		assert.NoError(t, err)
		assert.Equal(t, tc.want, options.showAnalyzer)
		assert.Equal(t, []string{"./..."}, options.args)
	}
	_, err := parseUserOptions([]string{"-show-analyzer=invalid"})
	assert.Error(t, err)
	assertContains(t, "-show-analyzer", err.Error())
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

func TestHasVetCacheBug(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		version  string
		affected bool
	}{
		{"go1.26.0", true},
		{"go1.26.8", true},
		{"go1.26.9", false},
		{"go1.27.0", true},
		{"go1.27.1", true},
		{"go1.27.2", false},
		{"go1.28.0", false},
		{"", false},
	} {
		t.Run(tc.version, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.affected, hasVetCacheBug(tc.version))
		})
	}
}
