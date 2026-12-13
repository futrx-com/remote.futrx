#!/usr/bin/env bash
# Run migration outside startup's health deadline with the chat store offline.

remote_storage_version() {
    "$1" storage-version 2>/dev/null
}

remote_check_storage_compatibility() {
    local binary="$1" data_dir="$2" schema
    [ -e "$data_dir/conversations.sqlite" ] || return 0
    if [ "$(remote_storage_version "$binary" || true)" != "conversations-sqlite-v2" ]; then
        echo "Refusing an application without SQLite schema-v2 compatibility over an existing conversation database." >&2
        return 1
    fi
    schema="$(DATA_DIR="$data_dir" "$binary" storage-schema 2>/dev/null)" || return 1
    case "$schema" in
        0|1|2) return 0 ;;
        *) echo "Unsupported conversation schema $schema; deployment is blocked." >&2; return 1 ;;
    esac
}

# Caddy can serve this public HTML while systemd swaps the backend process.
# Keep it outside DATA_DIR so Caddy needs no access to private application data.
remote_clear_upgrade_page() {
    rm -f -- "${FUTRX_UPGRADE_PAGE_DIR:-/run/remote-futrx-upgrade}/updating.html"
}

remote_migrate_conversations() (
    local binary="$1" data_dir="$2" service_name="$3" source_dir="$4" version="$5"
    local page_dir="${FUTRX_UPGRADE_PAGE_DIR:-/run/remote-futrx-upgrade}"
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
    install -d -m 0755 "$page_dir" || return 1
    install -m 0644 "$source_dir/backend/cmd/remote/migration_screen.html" "$page_dir/updating.tmp" || return 1
    mv -f "$page_dir/updating.tmp" "$page_dir/updating.html" || return 1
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
    # Release scripts run after the chat import, while the screen still owns
    # the HTTP port and the importer has released the conversation lock.
    rm -f -- "$screen/progress" || return 1
    remote_run_host_migrations "$source_dir" "$data_dir" "$version" --offline || return 1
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
