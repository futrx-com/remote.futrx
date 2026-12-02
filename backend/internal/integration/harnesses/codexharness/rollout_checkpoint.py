"""Export a verified native fork directly, or read its fresh compaction record."""
import json
from pathlib import Path
import sys
import time
import uuid

home, rollout, thread, operation, offset, *cursor = sys.argv[1:]
root = Path(home).resolve(strict=True) / "sessions"
path = Path(rollout).resolve(strict=True)
if (root not in path.parents or str(uuid.UUID(thread)) != thread
        or not path.name.startswith("rollout-") or not path.name.endswith("-" + thread + ".jsonl")):
    sys.exit("Invalid fork rollout path")

def inherited_rows(file, seen, end=None):
    # Paginated forks store an immutable byte boundary into their parent's
    # physical rollout. The parent can keep growing after the fork.
    with file.open("rb") as source:
        header = json.loads(source.readline())
        if header["type"] != "session_meta" or header["payload"]["id"] in seen:
            raise ValueError("Invalid native rollout ancestry")
        meta = header["payload"]
        seen.add(meta["id"])
        base = meta.get("history_base")
        if base:
            parent = str(uuid.UUID(base["thread_id"]))
            limit = base["end_byte_offset"]
            if not isinstance(limit, int) or limit < 0:
                raise ValueError("Invalid parent rollout boundary")
            active = list(root.glob(f"*/*/*/rollout-*-{parent}.jsonl"))
            archived = root.parent / "archived_sessions"
            paths = active + list(archived.glob(f"rollout-*-{parent}.jsonl"))
            if len(paths) != 1 or not any(r in paths[0].resolve().parents for r in (root, archived)):
                raise ValueError("Cannot locate the native parent rollout")
            yield from inherited_rows(paths[0], seen, limit)
        while end is None or source.tell() < end:
            line = source.readline()
            if not line:
                if end is not None:
                    raise ValueError("Incomplete native parent rollout")
                break
            if end is not None and source.tell() > end:
                raise ValueError("Invalid offset inside a native record")
            yield json.loads(line)


with path.open("rb") as stream:
    if operation == "locate":
        print(stream.seek(0, 2))
    elif operation == "snapshot":
        items = []
        readable = True
        complete = False
        for row in inherited_rows(path, set()):
            kind, data = row["type"], row["payload"]
            if kind == "compacted":
                replacement = data.get("replacement_history")
                readable = isinstance(replacement, list)
                items = replacement if readable else []
            elif kind == "response_item":
                items.append(data)
            elif kind == "event_msg":
                if data.get("type") == "thread_rolled_back":
                    readable = False
                if data.get("type") == "task_complete" and cursor and data.get("turn_id") == cursor[0]:
                    complete = True
                    break
        if not readable or not items or (cursor and cursor[0] and not complete):
            sys.exit("Cannot verify the completed Codex turn in the fork rollout")
        # Codex passes base instructions separately from response input items.
        instructions = json.loads(stream.readline())["payload"].get("base_instructions")
        if instructions:
            items.insert(0, {"type": "base_instructions", "instructions": instructions})
        json.dump(items, sys.stdout, separators=(",", ":"))
    else:
        stream.seek(int(offset))
        # A completed turn can precede the rollout writer's flush. Never
        # consider a checkpoint inherited from the source fork.
        deadline = time.monotonic() + 5
        while time.monotonic() < deadline:
            position = stream.tell()
            line = stream.readline()
            if not line.endswith(b"\n"):
                stream.seek(position)
                time.sleep(0.05)
                continue
            row = json.loads(line)
            if row.get("type") == "compacted":
                items = row["payload"].get("replacement_history")
                if not isinstance(items, list) or not items:
                    sys.exit("Native compaction checkpoint has no replacement history")
                json.dump(items, sys.stdout, separators=(",", ":"))
                break
        else:
            sys.exit("No new compacted checkpoint appeared in the fork")
