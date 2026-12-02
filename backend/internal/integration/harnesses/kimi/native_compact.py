"""Request the built-in ACP /compact and export its fresh main-agent checkpoint."""
import base64
import http.client
import json
import os
from pathlib import Path
from queue import Queue
import re
import secrets
import signal
import subprocess
import sys
import tempfile
import time
from urllib.parse import parse_qs, urlsplit
from threading import Thread

def terminate(_signal, _frame):
    raise SystemExit("Native compaction cancelled")


signal.signal(signal.SIGTERM, terminate)
binary, source, *options = sys.argv[1:]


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
    applied = None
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
            applied = event["time"]
        if kind == "full_compaction.complete":
            if applied is None:
                raise RuntimeError("Kimi completed without applying a new checkpoint")
            return applied
    raise RuntimeError("Kimi exited before compaction completed")


def portable_media(messages, origin, fork, blobs):
    for message in messages:
        content = message.get("content", [])
        if not isinstance(content, list):
            continue
        for part in content:
            key = {"image_url": "imageUrl", "audio_url": "audioUrl", "video_url": "videoUrl"}.get(part["type"])
            if not key:
                continue
            url = part[key]["url"]
            prefix = f"{origin}/api/sessions/{fork}/blobs/"
            if url.startswith(prefix):
                parsed = urlsplit(url)
                digest = parsed.path.rsplit("/", 1)[1]
                mime = parse_qs(parsed.query)["mime"][0]
            elif url.startswith("blobref:"):
                mime, digest = url[len("blobref:"):].split(";", 1)
            else:
                continue
            if not re.fullmatch("[0-9a-f]{64}", digest):
                raise ValueError("Invalid Kimi attachment reference")
            encoded = base64.b64encode((blobs / digest).read_bytes()).decode("ascii")
            part[key]["url"] = f"data:{mime};base64,{encoded}"


def stop(process):
    process.terminate()
    try:
        process.wait(timeout=1)
    except subprocess.TimeoutExpired:
        process.kill()
        process.wait()


def model_context(binary, fork, directory, applied):
    # Use Kimi's own model-history projection. Its journal also contains
    # superseded turns, undo records and full pre-compaction tool outputs.
    with tempfile.TemporaryDirectory(prefix="remote-kimi-context-") as private:
        bucket = Path(private) / "sessions" / "fork"
        bucket.mkdir(parents=True)
        (bucket / fork).symlink_to(directory, target_is_directory=True)
        token = secrets.token_urlsafe()
        vis = subprocess.Popen([binary, "vis", "--no-open", "--host", "127.0.0.1", "--port", "0"],
                               env={**os.environ, "KIMI_CODE_HOME": private, "VIS_AUTH_TOKEN": token},
                               stdout=subprocess.PIPE, text=True)
        try:
            banner = vis.stdout.readline().strip()
            match = re.fullmatch(r"kimi vis is running at (http://127\.0\.0\.1:(\d+))/", banner)
            if not match:
                raise RuntimeError("Kimi did not open its native model-context view")
            conn = http.client.HTTPConnection("127.0.0.1", int(match[2]))
            try:
                conn.request("GET", f"/api/sessions/{fork}/context?agent=main&history=model",
                             headers={"Authorization": "Bearer " + token})
                response = conn.getresponse()
                if response.status != 200:
                    raise RuntimeError(f"Kimi context export failed ({response.status})")
                view = json.load(response)
            finally:
                conn.close()
            rows = view["messages"]
            if (view["sessionId"] != fork or view["agentId"] != "main" or
                    (applied is not None and not any(row["source"] == "compaction_summary" and row["time"] == applied for row in rows))):
                raise RuntimeError("Kimi model view does not contain the fresh checkpoint")
            messages = [row["message"] for row in rows]
            portable_media(messages, match[1], fork, directory / "agents" / "main" / "blobs")
            return messages
        finally:
            stop(vis)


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
    applied = None
    if options != ["--export"]:
        with paths[0].open("rb") as journal:
            journal.seek(0, 2)
            result, receipt = request(server, 3, "session/prompt", {
                "sessionId": fork, "prompt": [{"type": "text", "text": "/compact"}]})
            if result.get("stopReason") != "end_turn" or not receipt.startswith("Context compaction started"):
                raise RuntimeError("Kimi did not start manual compaction")
            applied = checkpoint(server, journal)
    items = model_context(binary, fork, paths[0].parents[2], applied)
finally:
    try:
        if fork is not None and server.poll() is None:
            request(server, 4, "session/delete", {"sessionId": fork})
    finally:
        stop(server)
json.dump(items, sys.stdout, separators=(",", ":"))
