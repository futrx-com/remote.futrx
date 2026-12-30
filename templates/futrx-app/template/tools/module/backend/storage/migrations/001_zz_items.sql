CREATE TABLE zz_items (
  id TEXT PRIMARY KEY,
  title TEXT NOT NULL,
  details TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL, -- UTC
  updated_at TEXT NOT NULL
) STRICT;

CREATE INDEX zz_items_by_time ON zz_items (created_at DESC);
