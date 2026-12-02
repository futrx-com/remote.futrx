"""Request the built-in ACP /compact and export its fresh main-agent checkpoint."""
import json
import os
from pathlib import Path
from queue import Queue
import re
import signal
import subprocess
import sys
import time
from threading import Thread

def terminate(_signal, _frame):
    raise SystemExit("Native compaction cancelled")


signal.signal(signal.SIGTERM, terminate)
binary, source = sys.argv[1:]


# ACP can send notifications while background compaction writes its journal.
# Keep draining stdout so a full notification pipe cannot stall the native job.
responses = Queue()


def read_responses(stream):
    try:
        for line in stream:
            msg = json.loads(line)
            update = msg.get("params", {}).get("update", {})
            if "id" in msg or update.get("sessionUpdate") == "agent_message_chunk":
                responses.put(msg)
    finally:
        responses.put(None)


def request(server, number, method, params):
    frame = {"jsonrpc": "2.0", "id": number, "method": method, "params": params}
    server.stdin.write(json.dumps(frame) + "\n")
    server.stdin.flush()
    receipt = ""
    while (msg := responses.get()) is not None:
        if msg.get("method") == "session/update":
            update = msg["params"]["update"]
            if update.get("sessionUpdate") == "agent_message_chunk":
                receipt += update.get("content", {}).get("text", "")
        elif msg.get("id") == number:
            if "error" in msg:
                raise RuntimeError(f"Kimi rejected {method}")
            return msg["result"], receipt
    responses.put(None)  # Cleanup requests must also observe EOF.
    raise RuntimeError(f"Kimi closed during {method}")


def checkpoint(server, journal):
    summary = None
    while server.poll() is None:
        position = journal.tell()
        line = journal.readline()
        if not line.endswith(b"\n"):
            journal.seek(position)
            time.sleep(0.1)
            continue
        event = json.loads(line)
        kind = event.get("type")
        if kind == "full_compaction.cancel":
            raise RuntimeError("Kimi cancelled native compaction")
        if kind == "context.apply_compaction":
            summary = event.get("summary")
            if isinstance(summary, dict):
                summary = "".join(part["text"] for part in summary.get("content", [])
                                  if part.get("type") == "text")
            if not summary:
                summary = event.get("contextSummary")
        if kind == "full_compaction.complete":
            if isinstance(summary, str) and summary.strip():
                return summary
            raise RuntimeError("Kimi returned no portable checkpoint")
    raise RuntimeError("Kimi exited before compaction completed")


server = subprocess.Popen([binary, "acp"], stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          text=True, encoding="utf-8")
Thread(target=read_responses, args=(server.stdout,), daemon=True).start()
fork = None
try:
    init, _ = request(server, 1, "initialize", {"protocolVersion": 1, "clientCapabilities": {}})
    if "fork" not in init.get("agentCapabilities", {}).get("sessionCapabilities", {}):
        raise RuntimeError("Kimi does not advertise native session forks")
    result, _ = request(server, 2, "session/fork",
                        {"sessionId": source, "cwd": os.getcwd(), "mcpServers": []})
    candidate = result["sessionId"]
    if candidate == source or not re.fullmatch(r"[a-zA-Z0-9_-]+", candidate):
        raise RuntimeError("Kimi did not create an isolated session")
    fork = candidate
    sessions = Path(os.environ["KIMI_CODE_HOME"]).resolve() / "sessions"
    paths = list(sessions.glob(f"*/{fork}/agents/main/wire.jsonl"))
    if len(paths) != 1 or sessions not in paths[0].resolve().parents:
        raise RuntimeError("Cannot locate the fork's main-agent journal")
    with paths[0].open("rb") as journal:
        journal.seek(0, 2)
        result, receipt = request(server, 3, "session/prompt", {
            "sessionId": fork, "prompt": [{"type": "text", "text": "/compact"}]})
        if result.get("stopReason") != "end_turn" or not receipt.startswith("Context compaction started"):
            raise RuntimeError("Kimi did not start manual compaction")
        summary = checkpoint(server, journal)
except Exception:
    if fork is not None and server.poll() is None:
        request(server, 4, "session/delete", {"sessionId": fork})
    raise
else:
    request(server, 4, "session/delete", {"sessionId": fork})
    sys.stdout.write(summary)
finally:
    server.terminate()
    try:
        server.wait(timeout=1)
    except subprocess.TimeoutExpired:
        server.kill()
        server.wait()
