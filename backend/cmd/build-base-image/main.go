// build-base-image rebuilds the futrx-remote-dev-base LXD image used by
// every project container. Run it after changing Node, any configured agent
// profile or CLI, or an apt dependency in the install script.
//
// Usage:
//
//	go run ./cmd/build-base-image                 # build into the default alias
//	go run ./cmd/build-base-image -overwrite      # replace the existing alias once built
//	go run ./cmd/build-base-image -alias mybase   # publish under a custom alias
//
// This binary is self-contained: it requires only the `lxc` CLI on PATH and
// network access to apt + npm. Re-running it on a fresh host is the one-shot
// bootstrap for the application's container fleet.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/internal/containerstack"
	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	corelxd "github.com/futrx-com/remote.futrx.com/internal/core/lxd"
	containerimage "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/image"
	harnessbuiltin "github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/builtin"
)

func main() {
	alias := flag.String("alias", containerimage.Alias, "image alias to publish under")
	overwrite := flag.Bool("overwrite", false, "replace any existing image at -alias once the new one has built")
	flag.Parse()

	log.SetFlags(log.Ltime)

	if err := run(*alias, *overwrite); err != nil {
		log.Fatal(err)
	}
}

// stagingSuffix names the alias an -overwrite build publishes to before it
// replaces the image at the real alias.
const stagingSuffix = "-staging"

// run builds and publishes the base image under alias. With overwrite, it
// replaces any existing image at alias only once the new one has built.
func run(alias string, overwrite bool) error {
	lxcClient := corelxd.New()
	if !lxcClient.Available() {
		return errors.New("lxc CLI not found on PATH - install LXD on the host first")
	}
	harnessModules, err := harnessbuiltin.NewCatalog(coreconfig.LoadHost())
	if err != nil {
		return fmt.Errorf("configure agent modules: %w", err)
	}
	containerStack := containerstack.New(
		lxcClient,
		harnessModules.Profiles(),
		containerstack.Options{
			ImageBuildProgress: newLogBuildProgressReporter(log.Default()),
			LaunchTimeout:      coreconfig.LoadServer().ContainerLaunchTimeout,
		},
	)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()

	// With -overwrite the new image is built under a staging alias and
	// swapped in only after it built: deleting the published image first
	// left a host unable to create projects whenever the rebuild failed (a
	// slow mirror hitting the timeout was enough).
	target := alias
	if overwrite {
		target = alias + stagingSuffix
		deleteImage(ctx, lxcClient, target)
	}

	log.Printf("building %q from %q...", target, containerimage.SourceImage)
	log.Printf("(the first build can take up to 10 minutes; progress is reported every 30 seconds)")

	if err := containerStack.Images.Build(ctx, target); err != nil {
		if overwrite {
			deleteImage(ctx, lxcClient, target)
			log.Printf("kept the existing %q image", alias)
		}
		return fmt.Errorf("build failed: %w", err)
	}

	if overwrite {
		log.Printf("replacing existing image %q (if any)...", alias)
		deleteImage(ctx, lxcClient, alias)
		if out, err := lxcClient.Run(ctx, "image", "alias", "rename", target, alias); err != nil {
			return fmt.Errorf("publish %q as %q: %w; output: %s", target, alias, err, out)
		}
	}

	log.Printf("done. published %q. new project containers will launch from this image.", alias)
	return nil
}

// deleteImage removes the image at alias, best effort: a missing alias is
// fine.
func deleteImage(ctx context.Context, lxcClient *corelxd.Client, alias string) {
	if out, err := lxcClient.Run(ctx, "image", "delete", alias); err != nil {
		log.Printf("note: image delete %q returned: %v; output: %s", alias, err, out)
	}
}
