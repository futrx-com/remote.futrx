package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/stores/chatmigration"
	"github.com/futrx-com/remote.futrx.com/internal/stores/sqlitechat"
)

func runChatMigration(ctx context.Context, root string, out io.Writer) error {
	var lastChat string
	var lastReport time.Time
	var report func(int, int)
	updating := os.Getenv("FUTRX_MIGRATION_SCREEN") == "1"
	if updating {
		path := filepath.Join(root, migrationBuild, "progress")
		last := -1
		report = func(done, total int) {
			if total == 0 {
				return
			}
			value := done * 100 / total
			if value == last {
				return
			}
			if err := os.WriteFile(path+".tmp", []byte(strconv.Itoa(value)), 0600); err == nil {
				if os.Rename(path+".tmp", path) == nil {
					last = value
				}
			}
		}
	}
	result, err := chatmigration.Run(ctx, root, chatmigration.Options{
		CleanupCompletedSources: updating,
		ChatsImported:           report,
		Progress: func(p sqlitechat.ImportProgress) error {
			if lastChat == string(p.ChatID) && time.Since(lastReport) < time.Second {
				return nil
			}
			lastChat = string(p.ChatID)
			lastReport = time.Now()
			// Only identifiers and counts: chat contents never enter upgrade logs.
			_, err := fmt.Fprintf(out, "Imported chat %s: %d events, byte %d\n", p.ChatID, p.EventCount, p.ByteOffset)
			return err
		},
	})
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}
