"""Export the active message chain from Claude's freshly compacted native fork."""
import json
import os
from pathlib import Path
import shlex
import signal
import subprocess
import sys
import tempfile
import uuid


def terminate(_signal, _frame):
    raise SystemExit("Native compaction cancelled")


def active_context(path, boundary_id=None, summary=None, through=None):
    # Fork transcripts can contain the entire original chat. Keep offsets for
    # ancestry resolution and load payloads only for the retained chain.
    parents, offsets = {}, {}
    boundaries = {}
    with path.open("rb") as stream:
        offset = 0
        for line in stream:
            row = json.loads(line)
            key = row.get("uuid")
            if key and "parentUuid" in row and not row.get("isSidechain") and not row.get("teamName"):
                offsets[key] = offset
                parents[key] = row["parentUuid"]
                if row.get("subtype") == "compact_boundary":
                    boundaries[key] = row
                if through and key == through:
                    break
            offset += len(line)
    leaves = set(offsets).difference(parents.values())
    leaf = through or next(key for key in reversed(offsets) if key in leaves)
    if leaf not in offsets:
        raise ValueError("Missing retained Claude turn")
    # A transcript may contain abandoned branches. Select the compaction
    # boundary on the requested leaf's parent chain before applying its anchors.
    cursor = leaf
    visited = set()
    while cursor is not None and cursor not in boundaries:
        if cursor in visited:
            raise ValueError("Cycle in Claude transcript ancestry")
        visited.add(cursor)
        cursor = parents[cursor]
    boundary = boundaries.get(cursor, {})
    if boundary_id and cursor != boundary_id:
        raise ValueError("Claude's active chain does not reach the manual compact")
    meta = boundary.get("compactMetadata", {})
    if boundary_id and (boundary.get("subtype") != "compact_boundary" or meta.get("trigger") != "manual"):
        raise ValueError("Missing manual compact boundary in Claude fork")

    preserved = meta.get("preservedMessages") or meta.get("preservedSegment")
    if preserved:
        anchor = preserved["anchorUuid"]
        if "uuids" in preserved:
            kept = preserved["uuids"]
        else:
            # The older representation names both ends of a contiguous parent chain.
            kept = []
            cursor = preserved["tailUuid"]
            visited = set()
            while cursor not in visited:
                visited.add(cursor)
                kept.append(cursor)
                if cursor == preserved["headUuid"]:
                    break
                cursor = parents[cursor]
            else:
                raise ValueError("Cycle in Claude preserved segment")
            kept.reverse()
        if anchor not in offsets or not kept or any(key not in offsets for key in kept):
            raise ValueError("Incomplete Claude preserved messages")
        successors = [key for key, parent in parents.items() if parent == anchor and key not in kept]
        for key, parent in zip(kept, [anchor, *kept[:-1]]):
            parents[key] = parent
        for key in successors:
            parents[key] = kept[-1]

    # Claude's fork has one writer. Walk its final active leaf to the new
    # boundary, including any older messages explicitly retained at an anchor.
    cursor = leaf
    chain = []
    seen = set()
    while cursor != boundary.get("uuid"):
        if cursor in seen or cursor not in offsets:
            raise ValueError("Claude's active chain does not reach its new boundary")
        seen.add(cursor)
        chain.append(offsets[cursor])
        cursor = parents[cursor]
    with path.open("rb") as stream:
        rows = []
        for offset in reversed(chain):
            stream.seek(offset)
            row = json.loads(stream.readline())
            if row.get("type") != "progress":
                rows.append(row)
    if summary is not None and not any(row.get("isCompactSummary") and summary in str(row.get("message", {}).get("content", "")) for row in rows):
        raise ValueError("Claude's retained history does not contain the new compact summary")
    return rows


def compact(cmd, fork):
    boundary_id = None
    with subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE) as process:
        try:
            process.stdin.write(b"/compact\n")
            process.stdin.close()
            for line in process.stdout:
                sys.stdout.buffer.write(line)
                row = json.loads(line)
                if (row.get("type") == "system" and row.get("subtype") == "compact_boundary"
                        and row.get("session_id") == fork):
                    boundary_id = row["uuid"]
            if process.wait() or not boundary_id:
                raise ValueError("Claude did not complete a fresh native compact boundary")
        finally:
            if process.poll() is None:
                process.kill()
    return boundary_id


def write_items(rows):
    items = json.dumps(rows, separators=(",", ":"))
    for start in range(0, len(items), 65536):
        print(json.dumps({"type": "remote_compaction_chunk", "result": items[start:start + 65536]}))
    print(json.dumps({"type": "remote_compaction_end"}))


signal.signal(signal.SIGTERM, terminate)
binary, source, *args = sys.argv[1:]
fork = str(uuid.uuid4())
projects = (Path(os.environ.get("CLAUDE_CONFIG_DIR") or Path.home() / ".claude") / "projects").resolve()
if args[:1] == ["--export-at"]:
    if str(uuid.UUID(source)) != source:
        sys.exit("Invalid Claude source session")
    paths = list(projects.glob("*/" + source + ".jsonl"))
    if len(paths) != 1 or paths[0].resolve().parent.parent != projects:
        sys.exit("Cannot locate the native Claude source transcript")
    write_items(active_context(paths[0], through=args[1] or None))
    print(json.dumps({"type": "result", "subtype": "success", "is_error": False}))
    sys.exit(0)

with tempfile.TemporaryDirectory(prefix="remote-claude-compact-") as private:
    receipt = Path(private) / "post-compact.json"
    hook = {"type": "command", "command": "cat > " + shlex.quote(str(receipt))}
    settings = {"hooks": {"PostCompact": [{"matcher": "manual", "hooks": [hook]}]}}
    cmd = [binary, *args, "--session-id", fork, "--settings", json.dumps(settings)]
    try:
        boundary_id = compact(cmd, fork)
        event = json.loads(receipt.read_bytes())
        if (event.get("session_id") != fork or fork == source
                or event.get("hook_event_name") != "PostCompact" or event.get("trigger") != "manual"):
            sys.exit("Claude returned a checkpoint for a different operation")
        path = Path(event["transcript_path"]).resolve(strict=True)
        if path.parent.parent != projects or path.name != fork + ".jsonl":
            sys.exit("Claude returned an unexpected fork transcript path")
        summary = event.get("compact_summary")
        if not isinstance(summary, str) or not summary.strip():
            sys.exit("Claude returned an empty compaction receipt")
        write_items(active_context(path, boundary_id, summary))
    finally:
        # Remove only the transcript created for this one-use UUID, including
        # when Claude exits before writing its PostCompact receipt.
        for path in projects.glob("*/" + fork + ".jsonl"):
            path.unlink(missing_ok=True)
