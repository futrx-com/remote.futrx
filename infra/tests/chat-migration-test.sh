#!/usr/bin/env bash
set -euo pipefail

INFRA_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
. "$INFRA_DIR/lib/chat-migration.sh"
TEST_DIR="$(mktemp -d)"
trap 'rm -rf -- "$TEST_DIR"' EXIT
export TEST_DIR
mkdir -p "$TEST_DIR/data"
fail() { echo "FAIL: $*" >&2; exit 1; }

cat > "$TEST_DIR/current" <<'EOF'
#!/usr/bin/env bash
case "$1" in
 storage-version) echo conversations-sqlite-v2 ;;
 storage-schema) if [ -f "$DATA_DIR/schema" ]; then cat "$DATA_DIR/schema"; else echo 2; fi ;;
 storage-status) [ -f "$DATA_DIR/status" ] && cat "$DATA_DIR/status" ;;
 migrate-chats)
  [ "${MIGRATION_FAIL:-0}" != 1 ] || exit 1
  [ "$(tail -1 "$TEST_DIR/calls")" = 'stop test.service' ] || exit 9
  echo migration >> "$TEST_DIR/calls"
  touch "$DATA_DIR/conversations.sqlite"
  echo complete > "$DATA_DIR/status"
 ;;
 *) exit 1 ;;
esac
EOF
cat > "$TEST_DIR/previous" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF
chmod +x "$TEST_DIR/current" "$TEST_DIR/previous"
cat > "$TEST_DIR/v1" <<'EOF'
#!/usr/bin/env bash
[ "$1" = storage-version ] && echo conversations-sqlite-v1
EOF
chmod +x "$TEST_DIR/v1"
systemctl() { printf '%s\n' "$*" >> "$TEST_DIR/calls"; }

# Sparse logs exercise a low-space upgrade without consuming the test host's disk.
space_dir="$TEST_DIR/candidate/data"
mkdir -p "$space_dir/chats/one" "$space_dir/chats/two"
python3 - "$space_dir" <<'PY'
import shutil, sys
from pathlib import Path
root = Path(sys.argv[1])
for chat in (root / "chats").iterdir():
    with (chat / "events.jsonl").open("wb") as log:
        log.truncate(shutil.disk_usage(root).total // 6 + 1)
PY
mkdir -p "$TEST_DIR/candidate/infra"
ln -s "$INFRA_DIR/lib" "$TEST_DIR/candidate/infra/lib"
if (
 . "$INFRA_DIR/install.sh"
 INSTALL_DIR="$TEST_DIR/candidate"
 INFRA_DIR="$INSTALL_DIR/infra"  # No host convergence steps in this fixture.
 remote_converge_host
) 2>"$TEST_DIR/error"; then
 fail "low-space installer reached host convergence"
fi
grep -Eq 'Free another [0-9]+\.[0-9] GB' "$TEST_DIR/error" || fail "installer missed disk shortfall"
touch "$space_dir/conversations.sqlite"  # An interrupted migration can leave a database.
if remote_migrate_conversations "$TEST_DIR/current" "$space_dir" test.service 2>"$TEST_DIR/error"; then
 fail "low disk space allowed migration"
fi
grep -Eq 'Free another [0-9]+\.[0-9] GB' "$TEST_DIR/error" || fail "missing disk shortfall in GB"
[ ! -e "$TEST_DIR/calls" ] && [ ! -d "$space_dir/conversation-migration" ] || fail "chat was paused"
python3 - "$space_dir/conversations.sqlite" <<'PY'
import sqlite3, sys
with sqlite3.connect(sys.argv[1]) as db:
    db.execute("CREATE TABLE conversation_migration(id INTEGER, status TEXT)")
    db.execute("INSERT INTO conversation_migration VALUES(1, 'complete')")
PY
remote_check_chat_migration_space "$space_dir" || fail "completed import checked retained backups"

# Legacy deployments without a database retain their pre-migration behavior.
remote_migrate_conversations "$TEST_DIR/previous" "$TEST_DIR/data" test.service
[ ! -e "$TEST_DIR/calls" ] || fail "legacy candidate unexpectedly stopped service"
remote_migrate_conversations "$TEST_DIR/current" "$TEST_DIR/data" test.service
printf 'stop test.service\nmigration\n' > "$TEST_DIR/expected"
cmp "$TEST_DIR/expected" "$TEST_DIR/calls" || fail "migration ran before backend stop"

if remote_check_storage_compatibility "$TEST_DIR/previous" "$TEST_DIR/data" 2>"$TEST_DIR/error"; then
 fail "old candidate accepted over SQLite"
fi
if remote_storage_rollback_safe "$TEST_DIR/current" "$TEST_DIR/previous" "$TEST_DIR/data" 2>"$TEST_DIR/error"; then
 fail "JSONL rollback accepted after completed cutover"
fi
grep -q 'cutover is complete' "$TEST_DIR/error" || fail "unsafe rollback message missing"
remote_storage_rollback_safe "$TEST_DIR/current" "$TEST_DIR/current" "$TEST_DIR/data"
if remote_storage_rollback_safe "$TEST_DIR/current" "$TEST_DIR/v1" "$TEST_DIR/data" 2>"$TEST_DIR/error"; then
 fail "schema-v1 rollback accepted after schema-v2 cutover"
fi
grep -q 'incompatible' "$TEST_DIR/error" || fail "schema rollback message missing"
echo 1 > "$TEST_DIR/data/schema"
remote_storage_rollback_safe "$TEST_DIR/current" "$TEST_DIR/v1" "$TEST_DIR/data"
echo 2 > "$TEST_DIR/data/schema"
echo importing > "$TEST_DIR/data/status"
remote_storage_rollback_safe "$TEST_DIR/current" "$TEST_DIR/previous" "$TEST_DIR/data"
rm "$TEST_DIR/data/status"
if remote_storage_rollback_safe "$TEST_DIR/current" "$TEST_DIR/previous" "$TEST_DIR/data" 2>"$TEST_DIR/error"; then
 fail "uncertain status allowed JSONL rollback"
fi
if MIGRATION_FAIL=1 remote_migrate_conversations "$TEST_DIR/current" "$TEST_DIR/data" test.service; then
 fail "migration failure swallowed"
fi
# A screen-capable binary enters maintenance before the importer starts.
sed -e '/case "\$1" in/a\ migration-screen-version) echo 1 ;;' \
    -e "s/stop test.service/restart test.service/" "$TEST_DIR/current" > "$TEST_DIR/with-screen"
chmod +x "$TEST_DIR/with-screen"
systemctl() {
 printf '%s\n' "$*" >> "$TEST_DIR/calls"
 [ -d "$TEST_DIR/data/conversation-migration" ] || fail "screen missing at restart"
 touch "$TEST_DIR/data/conversation-migration/ready"
}
if MIGRATION_FAIL=1 remote_migrate_conversations "$TEST_DIR/with-screen" "$TEST_DIR/data" test.service; then
 fail "screen hid an import failure"
fi
[ "$(cat "$TEST_DIR/data/conversation-migration/progress")" = failed ] || fail "missing failure screen"
remote_migrate_conversations "$TEST_DIR/with-screen" "$TEST_DIR/data" test.service
[ ! -d "$TEST_DIR/data/conversation-migration" ] || fail "retry left application frozen"

echo 3 > "$TEST_DIR/data/schema"
if remote_check_storage_compatibility "$TEST_DIR/current" "$TEST_DIR/data" 2>"$TEST_DIR/error"; then
 fail "future schema accepted by older candidate"
fi

for path in deploy-app.sh qa/deploy-app.sh qa/deploy-local.sh steps/04-backend-svc.sh; do
 bash -n "$INFRA_DIR/$path"
 grep -q 'remote_migrate_conversations' "$INFRA_DIR/$path" || fail "missing migration phase: $path"
done
echo "Conversation migration deployment tests passed"
