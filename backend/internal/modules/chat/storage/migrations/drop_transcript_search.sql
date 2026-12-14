-- Run offline with the backend stopped. Keep the v2 branch columns so an
-- earlier v2 binary can rebuild its index after a rollback.
-- This private migration connection can free pages without zeroing the whole index into the WAL.
PRAGMA secure_delete=OFF;
BEGIN IMMEDIATE;
DROP TABLE IF EXISTS transcript_search;
UPDATE branches SET search_seq=0, search_pending_json='{}'
 WHERE search_seq<>0 OR length(search_pending_json)<>2;
COMMIT;
