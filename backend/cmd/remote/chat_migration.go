package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
)

// runChatMigration migrates conversations and optionally reports progress to the maintenance page.
func runChatMigration(ctx context.Context, root string, out io.Writer) error {
	var lastChat string
	var lastReport time.Time
	var report func(int, int)
	if os.Getenv("FUTRX_MIGRATION_SCREEN") == "1" {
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
	result, err := chatservice.Migrate(ctx, root, chatservice.MigrationOptions{
		ChatsImported: report,
		Progress: func(p chatservice.ImportProgress) error {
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
	if err := chatservice.MigrateAppDatabases(ctx, root); err != nil {
		return err
	}
	if result.SchemaUpgrade != nil {
		if r := result.SchemaUpgrade.SpaceReclaim; r != nil && r.Status == chat.ReclaimDeferred {
			const gib = 1 << 30
			log.Printf("Conversation compaction deferred for disk space. Preflight found %.2f GiB available and %.2f GiB estimated required. After freeing space, retry with Remote stopped using remote migrate-chats.", float64(r.AvailableBytes)/gib, float64(r.RequiredBytes)/gib)
		}
	}
	return json.NewEncoder(out).Encode(result)
}
