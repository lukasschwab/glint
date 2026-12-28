package preseterrors

import (
	"bufio"
	"fmt"
	"os"
)

type closer struct{}

func (closer) CLOSE() error          { return nil }
func (closer) CloseWithError() error { return nil }
func (closer) Flush() error          { return nil }
func Close() error                   { return nil }

func run(file *os.File, buf *bufio.Writer, errc chan error, c closer) {
	file.Close()
	defer file.Close()
	go file.Close()
	buf.Flush()
	fmt.Fprintf(file, "hello")
	os.Stdout.Write([]byte("hello"))
	os.Stderr.Sync()
	os.Setenv("a", "b")
	os.Unsetenv("a")
	os.Remove("a")
	go os.RemoveAll("a")
	c.CLOSE()
	closer{}.Flush()
	(file.Close)()

	file.Write(nil)    // want "unchecked error"
	os.Open("a")       // want "unchecked error"
	Close()            // want "unchecked error"
	c.CloseWithError() // want "unchecked error"
	<-errc             // want "unchecked error"

	_ = file.Close()
	_, _ = fmt.Fprintf(file, "hello")
	var _ = os.Remove("a")
	_, _ = file.Close(), os.Remove("a")
	_, _ = os.Remove("a"), Close() // want "unchecked error"
	_, _ = file.Write(nil)         // want "unchecked error"
	var _, _ = os.Open("a")        // want "unchecked error"
	_ = <-errc                     // want "unchecked error"

	// Matching is position-specific, not line-specific.
	for file.Close(); false; os.Open("a") { // want "unchecked error"
	}
	for os.Open("a"); false; file.Close() { // want "unchecked error"
	}
}
