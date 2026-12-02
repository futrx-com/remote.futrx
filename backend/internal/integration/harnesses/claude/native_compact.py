"""Run Claude's manual /compact on a disposable native fork."""
import json
from pathlib import Path
import shlex
import signal
import subprocess
import sys
import tempfile
import uuid

def terminate(_signal, _frame):
    raise SystemExit("Native compaction cancelled")


signal.signal(signal.SIGTERM, terminate)
binary, source, *args = sys.argv[1:]
fork = str(uuid.uuid4())
with tempfile.TemporaryDirectory(prefix="remote-claude-compact-") as private:
    receipt = Path(private) / "post-compact.json"
    hook = {"type": "command", "command": "cat > " + shlex.quote(str(receipt))}
    settings = {"hooks": {"PostCompact": [{"matcher": "manual", "hooks": [hook]}]}}
    cmd = [binary, *args, "--session-id", fork, "--settings", json.dumps(settings)]
    # Forward the native stream (including usage) to the existing parser.
    # Only the PostCompact hook can supply the portable checkpoint.
    subprocess.run(cmd, input=b"/compact\n", check=True)
    if not receipt.is_file():
        sys.exit("Claude did not return a PostCompact checkpoint")
    event = json.loads(receipt.read_bytes())
    if (event.get("session_id") != fork or fork == source
            or event.get("hook_event_name") != "PostCompact" or event.get("trigger") != "manual"):
        sys.exit("Claude returned a checkpoint for a different operation")
    summary = event.get("compact_summary")
    if not isinstance(summary, str) or not summary.strip():
        sys.exit("Claude returned an empty compaction checkpoint")
    print(json.dumps({"type": "remote_native_compaction", "result": summary}))
