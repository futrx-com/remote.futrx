package sqlitechat

import (
	"context"
	"database/sql"
)

const senderFieldsPresent = `SELECT EXISTS(SELECT 1 FROM pragma_table_info('events') WHERE name='sender_fields')`

// A nullable event column holds only recovered fields. Keeping them separate
// preserves the exact canonical payload and raw import bytes for verification.
// The column and completed-database backfill commit together. New and resumed
// imports fill it after source validation in the cutover transaction.
func upgradeSenderFields(ctx context.Context, db *sql.DB) error {
	var present bool
	if err := db.QueryRowContext(ctx, senderFieldsPresent).Scan(&present); err != nil || present {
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

func addSenderFields(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, "ALTER TABLE events ADD COLUMN sender_fields TEXT"); err != nil {
		return err
	}
	var importing bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM conversation_migration WHERE status='importing')").Scan(&importing); err != nil || importing {
		return err
	}
	_, err := tx.ExecContext(ctx, backfillSenderFields)
	return err
}

// Resolve the first subsequent completion within the same branch and turn.
// A user starts a new range even when the writer reused or omitted turn IDs.
// A completion without attribution still closes its range.
const backfillSenderFields = `
WITH boundaries AS MATERIALIZED (
 SELECT branch_id,turn_ordinal,seq,event_type,
 lag(CASE WHEN event_type='user' THEN seq ELSE seq+1 END,1,0)
 OVER (PARTITION BY branch_id,turn_ordinal ORDER BY seq) AS first_seq
 FROM events WHERE event_type IN ('user','complete')
), completions AS (
 SELECT b.branch_id,b.seq,b.turn_ordinal,max(b.first_seq,c.turn_start_seq) AS first_seq,c.turn_id,
 json_extract(c.payload_json,'$.provider') AS provider,
 nullif(json_extract(c.payload_json,'$.accountId'),'') AS account,
 nullif(json_extract(c.payload_json,'$.usage.model'),'') AS model
 FROM boundaries b JOIN events c ON c.branch_id=b.branch_id AND c.seq=b.seq
 WHERE b.event_type='complete'
)
UPDATE events AS e SET sender_fields=json_patch('{}',json_object(
 'provider', CASE WHEN coalesce(json_extract(e.payload_json,'$.provider'),'')='' THEN c.provider END,
 'accountId', CASE WHEN coalesce(json_extract(e.payload_json,'$.accountId'),'')='' THEN c.account END,
 'model', CASE WHEN e.event_type='user' AND coalesce(json_extract(e.payload_json,'$.model'),'')='' THEN c.model END
))
FROM completions c
WHERE e.branch_id=c.branch_id AND e.turn_ordinal=c.turn_ordinal AND e.turn_id=c.turn_id
 AND e.seq>=c.first_seq AND e.seq<c.seq AND coalesce(c.provider,'')!=''
 AND e.event_type IN ('user','assistant_text','tool_use_start','tool_use_end','attachment')
 AND (coalesce(json_extract(e.payload_json,'$.accountId'),'')='' OR json_extract(e.payload_json,'$.accountId')=c.account)
 AND coalesce(json_extract(e.payload_json,'$.provider'),'') IN ('',c.provider)
 AND (coalesce(json_extract(e.payload_json,'$.provider'),'')=''
   OR (coalesce(json_extract(e.payload_json,'$.accountId'),'')='' AND c.account IS NOT NULL)
   OR (e.event_type='user' AND coalesce(json_extract(e.payload_json,'$.model'),'')='' AND c.model IS NOT NULL))`
