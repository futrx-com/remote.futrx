CREATE TABLE schedule_jobs (
  job TEXT PRIMARY KEY,
  turn TEXT,        -- the last turn that ran, as "2026-01-31 08:00" on the user's clock
  ran_at TEXT,
  problem TEXT,     -- why the last run failed; empty if it went well
  notified_at TEXT,
  enabled INTEGER,  -- the user's switch; empty until they use it
  times TEXT        -- the user's own times as JSON; empty until they change them
) STRICT;
