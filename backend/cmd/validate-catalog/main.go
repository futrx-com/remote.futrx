// validate-catalog loads a catalog directory through Remote's application
// loader and exits non-zero when it rejects any application in it.
//
//	go run ./cmd/validate-catalog <dir>
//
// <dir> holds applications/<id>/application.json for each application: the
// layout of the built-in catalog and of an uploaded package.
//
// futrx-com/remote-applications runs this from its marketplace check
// (tools/marketplace) against Remote's main branch before it publishes an
// application. Its name, its single argument, and its exit status (0 valid,
// 1 rejected, 2 usage) are therefore a contract with that repository.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/features/applications/service"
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
