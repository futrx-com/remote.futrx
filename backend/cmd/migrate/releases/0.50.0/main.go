// Command 0.50.0 converts the offline package store once. It never loads
// legacy code or changes installed instances, project files or backend data.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"syscall"

	"golang.org/x/sys/unix"

	coreconfig "github.com/futrx-com/remote.futrx.com/internal/core/config"
	corestorage "github.com/futrx-com/remote.futrx.com/internal/core/storage"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/integration/marketplace"
	applicationsservice "github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
)

// legacyPackage contains the only fields needed from a source package.
type legacyPackage struct {
	ID      string
	Version string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if os.Getenv("DATA_DIR") == "" {
		log.Fatal("DATA_DIR is required")
	}
	// Preserve the private package-store modes when copying existing binaries.
	unix.Umask(0077)
	cfg := coreconfig.LoadServer()
	connect := func() (applicationsservice.Marketplace, error) {
		if cfg.AppMarketplaceURL == "" {
			return nil, errors.New("source applications require REMOTE_APP_MARKETPLACE_URL for the signed upgrade catalog")
		}
		key, err := os.ReadFile(filepath.Join(cfg.DataDir, "marketplace-signing.pub"))
		if err != nil {
			return nil, err
		}
		return marketplace.NewDistribution(cfg.AppMarketplaceURL, key, nil), nil
	}
	if err := migrate(ctx, cfg.DataDir, connect); err != nil {
		log.Fatal(err)
	}
}

// inventory reads only the identity and version of each legacy manifest.
// A server with no source packages needs neither a network nor a key.
func inventory(store string) ([]legacyPackage, error) {
	dir := filepath.Join(store, applications.PackageApplicationsDir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var old []legacyPackage
	for _, entry := range entries {
		id := entry.Name()
		if applications.IsCatalogMetadataDirectory(id) {
			continue
		}
		if !entry.IsDir() || !applications.ValidApplicationID(id) {
			return nil, fmt.Errorf("unexpected package entry %q", id)
		}
		root := filepath.Join(dir, id)
		if info, err := os.Lstat(filepath.Join(root, applications.BinaryMarkerFile)); err == nil {
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("invalid binary receipt for %s", id)
			}
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		raw, err := applicationsservice.ReadApplicationManifest(os.DirFS(root), "application.json")
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", id, err)
		}
		var pkg legacyPackage
		if err := json.Unmarshal(raw, &pkg); err != nil || pkg.ID != id || pkg.Version == "" {
			return nil, fmt.Errorf("invalid legacy manifest for %s", id)
		}
		old = append(old, pkg)
	}
	return old, nil
}

// migrate prepares an independent store on the same filesystem. Only after
// every signed replacement loads do we exchange directories in one operation.
// A retry after the exchange finds no source packages, even if the updater
// was interrupted before writing its host receipt.
func migrate(ctx context.Context, dataDir string, connect func() (applicationsservice.Marketplace, error)) error {
	// The running backend holds this lock. The maintenance screen does not.
	lock, err := os.OpenFile(filepath.Join(dataDir, ".conversations.lock"), os.O_CREATE|os.O_RDWR, corestorage.FileMode)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return fmt.Errorf("stop the backend before migrating applications: %w", err)
	}
	live := filepath.Join(dataDir, applications.PackageStoreDir)
	old, err := inventory(live)
	if err != nil {
		return err
	}
	if len(old) == 0 {
		return clearBuildCache(dataDir)
	}
	client, err := connect()
	if err != nil {
		return err
	}
	entries, err := client.Entries(ctx)
	if err != nil {
		return err
	}
	for _, pkg := range old {
		entry, ok := entries[pkg.ID]
		if !ok || len(entry.Versions) == 0 || entry.Latest().Binary == nil || !entry.Updates(pkg.Version) {
			return fmt.Errorf("no signed binary upgrade for %s %s", pkg.ID, pkg.Version)
		}
	}
	work, err := os.MkdirTemp(dataDir, ".precompiled-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	staged := filepath.Join(work, applications.PackageStoreDir)
	if err := os.Mkdir(staged, 0700); err != nil {
		return err
	}
	if err := os.CopyFS(staged, os.DirFS(live)); err != nil {
		return fmt.Errorf("stage package store: %w", err)
	}
	catalog, err := applicationsservice.OpenCatalog(applicationsservice.EmbeddedCatalog(), work)
	if err != nil {
		return err
	}
	for _, pkg := range old {
		entry := entries[pkg.ID]
		if err := replace(ctx, client, catalog, pkg.ID, entry); err != nil {
			return fmt.Errorf("upgrade %s: %w", pkg.ID, err)
		}
		log.Printf("staged %s %s -> %s", pkg.ID, pkg.Version, entry.Latest().Version)
	}
	for _, pkg := range catalog.Packages() {
		if pkg.Error != "" {
			return fmt.Errorf("staged package %s: %s", pkg.ID, pkg.Error)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := unix.Renameat2(unix.AT_FDCWD, staged, unix.AT_FDCWD, live, unix.RENAME_EXCHANGE); err != nil {
		return fmt.Errorf("activate binary package store: %w", err)
	}
	if err := corestorage.SyncDir(dataDir); err != nil {
		return err
	}
	return clearBuildCache(dataDir)
}

// replace uses the same checksum, manifest and executable checks as a new install.
func replace(ctx context.Context, client applicationsservice.Marketplace, catalog *applicationsservice.Catalog, id string, entry applicationsservice.MarketplaceEntry) error {
	release := entry.Latest()
	archive, err := client.OpenArchive(ctx, release)
	if err != nil {
		return err
	}
	defer archive.Body.Close()
	_, err = catalog.AddPackage(applications.PackageUpload{
		Archive: archive.Body, ContentLength: archive.ContentLength, ExpectedSHA256: release.SHA256,
		Filename: id + "-" + release.Version + ".zip", Actor: "Remote 0.50.0 update",
		ReleaseID: id, ReleaseVersion: release.Version, Binary: release.Binary, Predecessors: entry.Predecessors(),
	})
	return err
}

// clearBuildCache retires only the old host compiler's private directories
// and 16-hex cache entries. Keep verified binaries and all instance state.
func clearBuildCache(dataDir string) error {
	root, err := os.OpenRoot(filepath.Join(dataDir, applications.StoreDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	for _, dir := range []string{"build", "build-cache"} {
		if err := root.RemoveAll(dir); err != nil {
			return err
		}
	}
	files, err := fs.ReadDir(root.FS(), "bin")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	legacy := regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}-[a-f0-9]{16}(\.tmp)?$`)
	for _, file := range files {
		if file.Type().IsRegular() && legacy.MatchString(file.Name()) {
			if err := root.Remove(filepath.Join("bin", file.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
