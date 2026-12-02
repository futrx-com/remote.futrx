"""Check free space before upgrading a host with legacy conversation logs."""

import os
import shutil
import sqlite3
import stat
import sys
from contextlib import closing
from pathlib import Path


def migration_complete(data_dir):
    database = data_dir / "conversations.sqlite"
    try:
        database.stat()
    except FileNotFoundError:
        return False
    # The database can exist for an interrupted import. Read the committed
    # marker, including the WAL of a running server, without creating a store.
    with closing(sqlite3.connect(database.as_uri() + "?mode=ro", uri=True)) as db:
        if not db.execute(
            "SELECT 1 FROM sqlite_master WHERE type='table' AND name='conversation_migration'"
        ).fetchone():
            return False  # Interrupted before the migration schema was initialized.
        row = db.execute("SELECT status FROM conversation_migration WHERE id=1").fetchone()
    return row == ("complete",)


def check_space(data_dir):
    chats = data_dir / "chats"
    try:
        chats.stat()
    except FileNotFoundError:
        return
    if migration_complete(data_dir):
        return

    total = 0
    # Match the importer's source layout and count logical file bytes, including
    # sparse logs. An empty chat can legitimately have only meta.json.
    with os.scandir(chats) as entries:
        for chat in entries:
            if not chat.is_dir(follow_symlinks=False):
                continue
            log = Path(chat.path) / "events.jsonl"
            try:
                source = log.lstat()
            except FileNotFoundError:
                continue
            if not stat.S_ISREG(source.st_mode):
                raise ValueError(f"Expected a regular file at {log}")
            total += source.st_size

    required = 3 * total
    available = shutil.disk_usage(data_dir).free
    if available < required:
        raise ValueError(
            f"SQLite conversation migration requires {required:,} free bytes "
            f"(3 × {total:,} bytes of legacy JSONL). {data_dir} has {available:,} bytes "
            f"available. Free at least {required - available:,} more bytes and retry."
        )


if __name__ == "__main__":
    try:
        check_space(Path(sys.argv[1]).absolute())
    except (OSError, sqlite3.Error, ValueError) as error:
        sys.exit(f"Upgrade blocked. {error}")
