// Command migrate runs pending one-time release scripts for an upgraded project.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/futrx-com/remote.futrx.com/internal/config"
	"github.com/futrx-com/remote.futrx.com/internal/integration/lxc"
)

func main() {
	target := flag.String("target-version", "", "release through which to apply scripts")
	project := flag.String("project-id", "", "persistent project ID for migration receipts")
	container := flag.String("container", "", "running project container")
	created := flag.String("created-release", "", "release that created the project, if known")
	flag.Parse()
	if *container == "" || *project == "" || *target == "" || flag.NArg() != 0 {
		log.Fatal("usage: migrate --target-version RELEASE --project-id ID --container NAME [--created-release RELEASE]")
	}
	runner, err := newRunner(lxc.New(), *target, config.Load().DataDir)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runner.Apply(ctx, *project, *container, *created); err != nil {
		log.Fatal(err)
	}
}
