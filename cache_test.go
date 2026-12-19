package glint

import (
	"path/filepath"
	"testing"
)

func TestVetCacheKeyVersions(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		version    string
		role, path bool
	}{
		{"go1.26.0", false, false},
		{"go1.26.8", false, false},
		{"go1.26.9", true, false},
		{"go1.27rc1", false, false},
		{"go1.27.0", false, false},
		{"go1.27.1", false, false},
		{"go1.27.2", true, false},
		{"go1.28rc1", true, true},
		{"go1.28.0", true, true},
		{"go1.29.0", true, true},
		{"devel go1.29-12345", false, false},
		{"go1.28rc1-custom", false, false},
		{"", false, false},
	} {
		if got := vetHashesRootRole(tt.version); got != tt.role {
			t.Errorf("vetHashesRootRole(%q) = %v, want %v", tt.version, got, tt.role)
		}
		if got := vetHashesPaths(tt.version); got != tt.path {
			t.Errorf("vetHashesPaths(%q) = %v, want %v", tt.version, got, tt.path)
		}
	}
}

func TestCacheScopes(t *testing.T) {
	t.Parallel()
	cwd := t.TempDir()
	for _, v := range []string{"go1.26.0", "go1.26.9", "go1.27.1", "go1.27.2", "go1.28rc1"} {
		t.Run(v, func(t *testing.T) {
			env := goEnvironment{GOVERSION: v, GOROOT: "/go", GOMOD: filepath.Join(cwd, "go.mod")}
			scope := func(env goEnvironment, cwd string, options userOptions) string {
				t.Helper()
				scope, err := cacheScopeFor(env, cwd, options)
				if err != nil {
					t.Fatal(err)
				}
				return scope
			}
			target := userOptions{args: []string{"./..."}}
			first := scope(env, cwd, target)
			other := scope(env, filepath.Join(cwd, "pkg"), userOptions{args: []string{"."}})
			if (first == other) != vetHashesRootRole(v) {
				t.Fatalf("root cache scopes %q and %q unexpectedly equal/different", first, other)
			}
			if (first == "") != vetHashesPaths(v) {
				t.Fatalf("unexpected default scope %q for %s", first, v)
			}
			// Changing the GOROOT on Go versions without path-aware keys
			// must not reuse exports with old standard-library positions.
			otherEnv := env
			otherEnv.GOROOT = "/other-go"
			if got := scope(otherEnv, cwd, target); (got == first) != vetHashesPaths(v) {
				t.Fatalf("unexpected cross-GOROOT scope %q for %s", got, v)
			}
			fix := userOptions{args: []string{"-fix", "./..."}, fix: true}
			if scope(env, cwd, fix) == scope(env, filepath.Join(cwd, "other"), fix) {
				t.Fatal("fix archives shared between directories")
			}
		})
	}
}

func TestWorkspaceScope(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	work := filepath.Join(root, "go.work")
	writeTestFile(t, work, "go 1.26.0\nuse ./one\n")
	env := goEnvironment{GOVERSION: "go1.26.0", GOWORK: work}
	options := userOptions{args: []string{"./..."}}
	first, err := cacheScopeFor(env, root, options)
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, work, "go 1.26.0\nuse ./two\n")
	second, err := cacheScopeFor(env, root, options)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("legacy scope ignored changed workspace membership")
	}
}

func TestLegacyOverlayScope(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"go1.26.0", "go1.26.9", "go1.27.2"} {
		for _, options := range []userOptions{
			{args: []string{"-overlay=files.json", "./..."}},
			{args: []string{"-overlay", "files.json", "./..."}},
		} {
			env := goEnvironment{GOVERSION: v}
			first, err := cacheScopeFor(env, "/project", options)
			if err != nil {
				t.Fatal(err)
			}
			second, err := cacheScopeFor(env, "/project", options)
			if err != nil {
				t.Fatal(err)
			}
			if first == second {
				t.Fatalf("%s reused legacy overlay scope", v)
			}
		}
	}
}

func TestInvocationScope(t *testing.T) {
	t.Parallel()

	first := invocationScope([]string{"-unused=false", "./..."})
	if second := invocationScope([]string{"-unused=false", "./..."}); first != second {
		t.Fatalf("same arguments produced different scopes: %q != %q", first, second)
	}
	if other := invocationScope([]string{"-unused=false", "./pkg"}); first == other {
		t.Fatalf("different target sets produced the same scope: %q", first)
	}
}
