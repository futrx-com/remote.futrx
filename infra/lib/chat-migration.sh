#!/usr/bin/env bash
# Run migration outside startup's health deadline with the chat store offline.

remote_storage_version() {
    "$1" storage-version 2>/dev/null
}

remote_check_chat_migration_space() {
    [ -d "$1/chats" ] || return 0
    python3 - "$1" <<'PY'
import math
import shutil
import sqlite3
import sys
from pathlib import Path

data = Path(sys.argv[1]).resolve()
database = data / "conversations.sqlite"
if database.exists():
    with sqlite3.connect(database.as_uri() + "?mode=ro", uri=True) as db:
        marker = db.execute("SELECT 1 FROM sqlite_master WHERE name='conversation_migration'").fetchone()
        if marker and db.execute("SELECT status FROM conversation_migration WHERE id=1").fetchone() == ("complete",):
            sys.exit(0)  # Completed imports retain their JSONL backups.

required = 3 * sum(log.stat().st_size for log in (data / "chats").glob("*/events.jsonl"))
shortfall = required - shutil.disk_usage(data).free
if shortfall > 0:
    gb = math.ceil(shortfall / 100_000_000) / 10
    sys.exit(f"Chat migration needs more disk space. Free another {gb:.1f} GB on the server and retry the update.")
PY
}

remote_check_storage_compatibility() {
    local binary="$1" data_dir="$2" schema
    if [ "$(remote_storage_version "$binary" || true)" != "conversations-sqlite-v2" ]; then
        [ -e "$data_dir/conversations.sqlite" ] || return 0
        echo "Refusing an application without SQLite schema-v2 compatibility over an existing conversation database." >&2
        return 1
    fi
    remote_check_chat_migration_space "$data_dir" || return 1
    [ -e "$data_dir/conversations.sqlite" ] || return 0
    schema="$(DATA_DIR="$data_dir" "$binary" storage-schema 2>/dev/null)" || return 1
    case "$schema" in
        0|1|2) return 0 ;;
        *) echo "Unsupported conversation schema $schema; deployment is blocked." >&2; return 1 ;;
    esac
}

remote_migrate_conversations() (
    local binary="$1" data_dir="$2" service_name="$3"
    remote_check_storage_compatibility "$binary" "$data_dir" || return 1
    if [ "$(remote_storage_version "$binary" || true)" != "conversations-sqlite-v2" ]; then
        return 0
    fi
    if [ "$(DATA_DIR="$data_dir" "$binary" migration-screen-version 2>/dev/null || true)" != "1" ]; then
        systemctl stop "$service_name" || return 1
        DATA_DIR="$data_dir" "$binary" migrate-chats
        return $?
    fi

    local screen="$data_dir/conversation-migration"
    mkdir -p "$data_dir" || return 1
    exec 9>"$data_dir/.conversation-migration.lock" || return 1
    flock -n 9 || { echo "Another migration is running" >&2; return 1; }
    mkdir -p -m 0700 "$screen" || return 1
    rm -f -- "$screen/ready" "$screen/progress" || return 1
    # Keep failures visible across restarts. A retry clears the previous status.
    trap 'if [ -d "$screen" ]; then printf failed > "$screen/progress"; fi' EXIT
    echo "==> Starting the migration progress screen (chat writes paused)"
    systemctl restart "$service_name" || return 1
    local attempt
    for ((attempt=0; attempt<150; attempt++)); do
        [ ! -e "$screen/ready" ] || break
        sleep 0.2
    done
    if [ ! -e "$screen/ready" ]; then
        echo "Service did not acknowledge maintenance mode within 30 seconds" >&2
        return 1
    fi
    FUTRX_MIGRATION_SCREEN=1 DATA_DIR="$data_dir" "$binary" migrate-chats || return 1
    rm -f -- "$screen/ready" "$screen/progress" "$screen/progress.tmp" || return 1
    rmdir "$screen" || return 1
    trap - EXIT
)

remote_storage_rollback_safe() {
    local candidate="$1" previous="$2" data_dir="$3" status schema previous_version
    [ -e "$data_dir/conversations.sqlite" ] || return 0
    schema="$(DATA_DIR="$data_dir" "$candidate" storage-schema 2>/dev/null)" || {
        echo "Conversation schema is uncertain; automatic rollback is blocked." >&2
        return 1
    }
    previous_version="$(remote_storage_version "$previous" || true)"
    case "$previous_version:$schema" in
        conversations-sqlite-v2:0|conversations-sqlite-v2:1|conversations-sqlite-v2:2|conversations-sqlite-v1:0|conversations-sqlite-v1:1) return 0 ;;
        conversations-sqlite-*)
            echo "Conversation schema $schema is incompatible with $previous_version; automatic rollback is blocked. Recover with a compatible release and the current database." >&2
            return 1
            ;;
    esac
    case "$schema" in
        0|1|2) ;;
        *) echo "Unsupported conversation schema $schema; automatic rollback is blocked." >&2; return 1 ;;
    esac
    status="$(DATA_DIR="$data_dir" "$candidate" storage-status 2>/dev/null)" || {
        echo "Storage status is uncertain; automatic rollback is blocked." >&2
        return 1
    }
    case "$status" in
        legacy|importing) return 0 ;;
    esac
    echo "SQLite cutover is complete; restoring a JSONL-only binary would hide newer conversations. Service remains stopped; recover with a SQLite-compatible release." >&2
    return 1
}
