// Command migrate runs pending one-time release scripts: per project inside an
// upgraded project container, or once on the server host with --host.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
)

func main() {
	target := flag.String("target-version", "", "release through which to apply scripts; with --host, empty applies every script in this build")
	host := flag.Bool("host", false, "apply host scripts once for this server")
	offline := flag.Bool("offline", false, "with --host, apply scripts that require chat writes to be paused")
	project := flag.String("project-id", "", "persistent project ID for migration receipts")
	container := flag.String("container", "", "running project container")
	created := flag.String("created-release", "", "release that created the project, if known")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if *host {
		if *project != "" || *container != "" || *created != "" || flag.NArg() != 0 {
			log.Fatal("usage: migrate --host [--target-version RELEASE]")
		}
		runner, err := newHostRunner(runHostScript, *target, coreconfig.LoadServer().DataDir, *offline)
		if err != nil {
			log.Fatal(err)
		}
		if err := runner.Apply(ctx); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *offline || *container == "" || *project == "" || *target == "" || flag.NArg() != 0 {
		log.Fatal("usage: migrate --target-version RELEASE --project-id ID --container NAME [--created-release RELEASE]")
	}
	runner, err := newRunner(corelxd.New(), *target, coreconfig.LoadServer().DataDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := runner.Apply(ctx, *project, *container, *created); err != nil {
		log.Fatal(err)
	}
}
