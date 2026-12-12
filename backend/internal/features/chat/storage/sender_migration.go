package storage

import (
	"context"
	"database/sql"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

// A nullable event column holds only recovered fields. Keeping them separate
// preserves the exact canonical payload and raw import bytes for verification.
// The column and completed-database backfill commit together. New and resumed
// imports fill it after source validation in the cutover transaction.
func upgradeSenderFields(ctx context.Context, db *sql.DB) error {
	var present bool
	if err := db.QueryRowContext(ctx, chat.SenderFieldsPresentSQL).Scan(&present); err != nil || present {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := addSenderFields(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// addSenderFields adds the sender column in tx and, unless an import is still
// running, backfills it.
func addSenderFields(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "ALTER TABLE events ADD COLUMN sender_fields TEXT"); err != nil {
		return err
	}
	var importing bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM conversation_migration WHERE status='importing')").Scan(&importing); err != nil || importing {
		return err
	}
	_, err := tx.ExecContext(ctx, chat.BackfillSenderFieldsSQL)
	return err
}
