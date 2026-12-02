import sqlite3
import sys
import tempfile
import unittest
from contextlib import closing
from pathlib import Path
from types import SimpleNamespace
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "migrationcheck"))
from check import check_space


class MigrationSpaceTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.data = Path(tmp.name) / "data with spaces #1"
        self.db = self.data / "conversations.sqlite"

    def source(self, chat, size):
        path = self.data / "chats" / chat / "events.jsonl"
        path.parent.mkdir(parents=True)
        with path.open("wb") as file:
            file.truncate(size)

    def test_counts_only_migration_inputs_on_destination_volume(self):
        self.source("one", 10)
        self.source("two", 5)
        (self.data / "chats" / "empty").mkdir()
        (self.data / "chats" / "two" / "unrelated.jsonl").write_bytes(b"x" * 100)
        with patch("check.shutil.disk_usage", return_value=SimpleNamespace(free=44)) as disk:
            with self.assertRaisesRegex(ValueError, "45 free bytes.*44 bytes available.*1 more"):
                check_space(self.data)
            disk.assert_called_once_with(self.data)
            disk.return_value.free = 45
            check_space(self.data)
        self.assertFalse(self.db.exists())

    def test_interrupted_and_completed_cutover_with_retained_jsonl(self):
        self.source("one", 10)
        with closing(sqlite3.connect(self.db)) as db:
            db.execute("PRAGMA journal_mode=WAL")
            with patch("check.shutil.disk_usage", return_value=SimpleNamespace(free=0)) as disk:
                for statement in (
                    None,
                    "CREATE TABLE conversation_migration(id INTEGER PRIMARY KEY, status TEXT)",
                    "INSERT INTO conversation_migration VALUES (1, 'importing')",
                ):
                    if statement:
                        db.execute(statement)
                        db.commit()
                    with self.assertRaisesRegex(ValueError, "30 free bytes"):
                        check_space(self.data)
                db.execute("UPDATE conversation_migration SET status='complete'")
                db.commit()
                disk.reset_mock()
                check_space(self.data)
                disk.assert_not_called()

    def test_fresh_install_and_empty_chat(self):
        check_space(self.data)
        self.assertFalse(self.data.exists())
        self.source("empty", 0)
        with patch("check.shutil.disk_usage", return_value=SimpleNamespace(free=0)):
            check_space(self.data)

    def test_unreadable_migration_state_blocks_upgrade(self):
        self.source("one", 10)
        self.db.write_bytes(b"broken database")
        with self.assertRaises(sqlite3.DatabaseError):
            check_space(self.data)


if __name__ == "__main__":
    unittest.main()
