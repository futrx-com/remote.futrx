CREATE TABLE settings (
  name TEXT PRIMARY KEY,
  value TEXT NOT NULL, -- JSON
  updated_at TEXT NOT NULL
) STRICT;
