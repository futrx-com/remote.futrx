// OpenCode 2 imports auth.json when it creates or migrates its database.
// Subsequent ACP processes use the database, even after Remote rotates the
// access token in the file. Only touch the assigned provider in Remote's
// private XDG_DATA_HOME. Leave creation, migrations and session data to the CLI.
const { existsSync, readFileSync } = require("node:fs");
const { join } = require("node:path");
const { DatabaseSync } = require("node:sqlite");

function syncLogin(home, provider) {
  const dir = join(home, "opencode");
  const file = join(dir, "opencode.db");
  if (!existsSync(file)) return;

  const db = new DatabaseSync(file, { timeout: 5000 });
  try {
    db.exec("BEGIN IMMEDIATE");
    // v1 also has a credential table, but its rows are populated by the v2 migration.
    const v2 = db
      .prepare(
        "SELECT 1 FROM sqlite_master WHERE type='table' AND name='session_v2'",
      )
      .get();
    if (!v2) return;

    // Read under the write lock so another chat cannot restore an older token.
    const auth = readFileSync(join(dir, "auth.json"), "utf8");
    const login = JSON.parse(auth)[provider];
    const rows = db
      .prepare("SELECT id, value FROM credential WHERE integration_id = ?")
      .all(provider);
    if (rows.length !== 1 || !login || login.refresh) throw new Error();
    const stored = JSON.parse(rows[0].value);
    if (stored.type === "key" && login.type === "api" && login.key) {
      if (stored.key === login.key) return;
      stored.key = login.key;
    } else if (
      stored.type === "oauth" &&
      login.type === "oauth" &&
      login.access &&
      login.accountId &&
      stored.metadata?.accountID === login.accountId
    ) {
      if (
        stored.access === login.access &&
        stored.expires === login.expires &&
        stored.refresh === ""
      )
        return;
      stored.access = login.access;
      stored.expires = login.expires;
      stored.refresh = "";
    } else {
      throw new Error();
    }
    db.prepare(
      "UPDATE credential SET value = ?, time_updated = ? WHERE id = ?",
    ).run(JSON.stringify(stored), Date.now(), rows[0].id);
    db.exec("COMMIT");
  } finally {
    db.close();
  }
}

try {
  syncLogin(process.env.XDG_DATA_HOME, process.argv[1]);
} catch {
  // A JSON parse error can include the secret itself.
  console.error("OpenCode could not sync the assigned login");
  process.exitCode = 1;
}
