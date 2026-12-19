package glint

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// BenchmarkVetCache runs the same probe against this checkout or the module
// at GLINT_BENCH_DIR. Run with -benchtime=1x -count=5. Set GLINT_BENCH_TRACE=1
// in a separate run to count processes and analyzer executions (adds file I/O).
func BenchmarkVetCache(b *testing.B) {
	b.Setenv("GOWORK", "off")
	binary := filepath.Join(b.TempDir(), "probe")
	source, err := filepath.Abs("internal/testcmd/cacheprobe/main.go")
	if err != nil {
		b.Fatal(err)
	}
	build := exec.Command("go", "build", "-buildvcs=false", "-o", binary, source)
	build.Dir = os.Getenv("GLINT_BENCH_DIR")
	if out, err := build.CombinedOutput(); err != nil {
		b.Fatalf("build: %v\n%s", err, out)
	}

	// One shared dependency, 100 importers. Only the analyzer and its
	// dependencies are built outside the private fixture cache.
	const n = 100
	checkout := func(b *testing.B, dir string) {
		b.Helper()
		write := func(name, content string) {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0644); err != nil {
				b.Fatal(err)
			}
		}
		write("go.mod", "module example.org/bench\n\ngo 1.26.0\n")
		write("dep/dep.go", "package dep\nconst Value = 1\n")
		for i := range n {
			write(fmt.Sprintf("p%d/p.go", i), "package p\nimport \"example.org/bench/dep\"\nconst X = dep.Value\n")
		}
	}
	for _, scenario := range []string{"Cold", "Warm", "Narrow", "OtherCheckout"} {
		b.Run(scenario, func(b *testing.B) {
			b.StopTimer()
			a, other := b.TempDir(), b.TempDir()
			checkout(b, a)
			dirs := []string{a}
			if scenario == "OtherCheckout" {
				checkout(b, other)
				dirs = append(dirs, other)
			}
			trace := os.Getenv("GLINT_BENCH_TRACE") == "1"
			var cpu time.Duration
			var runs, procs int
			for range b.N {
				cache := b.TempDir()
				command := func(dir string, name string, args ...string) *exec.Cmd {
					c := exec.Command(name, args...)
					c.Dir = dir
					c.Env = append(os.Environ(), "GOCACHE="+cache)
					return c
				}
				// Warm compilation, but not analysis, for both path policies.
				for _, dir := range dirs {
					for _, trim := range []string{"-trimpath=true", "-trimpath=false"} {
						c := command(dir, "go", "build", trim, "./...")
						if out, err := c.CombinedOutput(); err != nil {
							b.Fatalf("compile fixture: %v\n%s", err, out)
						}
					}
				}
				check := func(c *exec.Cmd, want int, timed bool) {
					if timed {
						b.StartTimer()
					}
					out, err := c.CombinedOutput()
					if timed {
						b.StopTimer()
						if c.ProcessState != nil {
							cpu += c.ProcessState.UserTime() + c.ProcessState.SystemTime()
						}
					}
					if !isDiagnosticExit(err) || bytes.Count(out, []byte("cache probe for ")) != want {
						b.Fatalf("expected %d diagnostics: %v\n%s", want, err, out)
					}
				}
				if scenario != "Cold" {
					check(command(a, binary, "./..."), n+1, false)
				}
				c, want := command(a, binary, "./..."), n+1
				switch scenario {
				case "Narrow":
					c, want = command(a, binary, "./dep", "./p0"), 2
				case "OtherCheckout":
					c.Dir = other
				}
				if trace {
					dir := b.TempDir()
					c.Env = append(c.Env, "CACHEPROBE_TRACE="+dir, "CACHEPROBE_PROCESSES="+dir)
					check(c, want, true)
					files, err := os.ReadDir(dir)
					if err != nil {
						b.Fatal(err)
					}
					for _, file := range files {
						if filepath.Ext(file.Name()) == ".cfg" {
							procs++
						} else {
							runs++
						}
					}
				} else {
					check(c, want, true)
				}
			}
			b.ReportMetric(cpu.Seconds()*1000/float64(b.N), "cpu-ms/op")
			if trace {
				b.ReportMetric(float64(runs)/float64(b.N), "packages/op")
				b.ReportMetric(float64(procs)/float64(b.N), "cfg-procs/op")
			}
		})
	}
}
