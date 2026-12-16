// validate-catalog checks application source trees with the development
// catalog loader. It exits with 0 for success, 1 for validation errors or 2
// for incorrect usage.
//
// Run go run ./cmd/validate-catalog <dir> with application manifests at
// <dir>/applications/<id>/application.json.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

// run validates the catalog directory named by args and reports why it was
// rejected on stderr. A directory without applications/ is rejected rather
// than accepted as an empty catalog, so a wrong path never passes.
func run(args []string, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: validate-catalog <dir>")
		return 2
	}
	dir := args[0]
	if info, err := os.Stat(filepath.Join(dir, "applications")); err != nil || !info.IsDir() {
		fmt.Fprintf(stderr, "%s: no applications/ directory\n", dir)
		return 1
	}
	if _, err := applicationsservice.NewCatalog(os.DirFS(dir), nil); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
