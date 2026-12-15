package updatestatus

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// Maintenance is the marker that keeps the backend in maintenance mode: while
// it names a live process, new prompts are rejected but update progress is
// still served. The bytes, {"pid":<pid>,"startedAt":<unix>} and a newline,
// are what the server module reads and its tests pin.
type Maintenance struct {
	// Path is the marker file, data/self-update/maintenance.json by default.
	Path string
}

// Hold records that pid, started at startedAt, is replacing workspaces.
func (m Maintenance) Hold(pid int, startedAt time.Time) error {
	return writePrivateFile(m.Path, fmt.Appendf(nil, "{\"pid\":%d,\"startedAt\":%d}\n", pid, startedAt.Unix()))
}

// Release removes the marker; a marker that is already gone is not an error.
func (m Maintenance) Release() error {
	if err := os.Remove(m.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
