"""Read a single fork's fresh local compaction record beside its app-server."""
import json
from pathlib import Path
import sys
import time
import uuid

home, rollout, thread, operation, offset = sys.argv[1:]
root = Path(home).resolve(strict=True) / "sessions"
path = Path(rollout).resolve(strict=True)
if (root not in path.parents or str(uuid.UUID(thread)) != thread
        or not path.name.startswith("rollout-") or not path.name.endswith("-" + thread + ".jsonl")):
    sys.exit("Invalid fork rollout path")

with path.open("rb") as stream:
    if operation == "locate":
        print(stream.seek(0, 2))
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
