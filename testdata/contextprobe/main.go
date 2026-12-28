// contextprobe exercises contextcheck's cross-package facts with nolintlint.
package main

import (
	"github.com/lukasschwab/glint"
	"github.com/lukasschwab/glint/pkg/golangci/contextcheck"
	"github.com/lukasschwab/glint/pkg/nolint"
)

func main() {
	glint.MainWithOptions(glint.Options{ValidateDirectives: &nolint.Validation{}},
		contextcheck.New("example.com/org/demo"))
}
