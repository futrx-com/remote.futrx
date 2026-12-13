import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage.ts";
import type {
  TurnActivityState,
  TurnFileChange,
  TurnTally,
  TurnToolKind,
} from "@/modules/chat/models/turnInsight.ts";
import { diffService } from "@/modules/chat/services/diffService.ts";

type ToolPart = Extract<AssistantMessagePart, { kind: "tool" }>;

const toolKinds: Record<string, TurnToolKind> = {
  Bash: "command",
  Edit: "edit",
  MultiEdit: "edit",
  Write: "edit",
  NotebookEdit: "edit",
  Patch: "edit",
  Read: "read",
  Grep: "search",
  Glob: "search",
  WebSearch: "search",
  WebFetch: "search",
  Task: "agent",
  Agent: "agent",
};

const tallyOrder: TurnTally["kind"][] = [
  "edit",
  "command",
  "read",
  "search",
  "agent",
  "tool",
  "failed",
];

const tallyNouns: Record<TurnTally["kind"], [string, string]> = {
  edit: ["edit", "edits"],
  command: ["command", "commands"],
  read: ["read", "reads"],
  search: ["search", "searches"],
  agent: ["subagent", "subagents"],
  tool: ["tool call", "tool calls"],
  failed: ["failed", "failed"],
};

// Reads a turn's parts for what the run card says about them: what is happening
// now, what a finished run consisted of, and which files it touched. Everything
// is derived from tool calls the provider reported; nothing is inferred.
class TurnInsightService {
  toolKind(name: string): TurnToolKind {
    if (name.startsWith("Collab:")) return "agent";
    return toolKinds[name] ?? "tool";
  }

  activity(parts: AssistantMessagePart[]): TurnActivityState {
    if (
      parts.some(
        (part) =>
          (part.kind === "interaction" && part.status === "pending") ||
          (part.kind === "tool" &&
            part.name === "AskUserQuestion" &&
            part.status === "running"),
      )
    ) {
      return { label: "Waiting for your answer", waiting: true };
    }
    const last = [...parts]
      .reverse()
      .find((part) => part.kind !== "turn-status");
    const label =
      !last || last.kind === "thinking"
        ? "Thinking"
        : last.kind === "text"
          ? "Writing"
          : last.kind === "collaboration"
            ? "Coordinating subagents"
            : last.kind === "tool" && last.status === "running"
              ? this.toolActivity(last)
              : "Working";
    return { label, waiting: false };
  }

  tallies(parts: AssistantMessagePart[]): TurnTally[] {
    const counts = new Map<TurnTally["kind"], number>();
    const add = (kind: TurnTally["kind"]) =>
      counts.set(kind, (counts.get(kind) ?? 0) + 1);
    for (const part of parts) {
      if (part.kind === "collaboration") add("agent");
      if (part.kind !== "tool" || part.name === "AskUserQuestion") continue;
      add(this.toolKind(part.name));
      if (part.isError) add("failed");
    }
    return tallyOrder
      .filter((kind) => counts.has(kind))
      .map((kind) => {
        const count = counts.get(kind)!;
        return {
          kind,
          count,
          label: `${count} ${tallyNouns[kind][count === 1 ? 0 : 1]}`,
        };
      });
  }

  /** Files changed by calls that finished without an error, in first-touch order. */
  fileChanges(parts: AssistantMessagePart[]): TurnFileChange[] {
    const files = new Map<string, TurnFileChange>();
    for (const part of parts) {
      if (part.kind !== "tool" || part.status !== "done" || part.isError)
        continue;
      for (const change of this.changesOf(part)) {
        const previous = files.get(change.path);
        files.set(
          change.path,
          previous ? this.merge(previous, change) : change,
        );
      }
    }
    return [...files.values()];
  }

  private toolActivity(part: ToolPart): string {
    const text = (key: string) =>
      typeof part.input[key] === "string" ? (part.input[key] as string) : "";
    const file = this.fileName(text("file_path") || text("path"));
    switch (this.toolKind(part.name)) {
      case "command":
        return text("command")
          ? `Running ${this.clip(text("command"))}`
          : "Running a command";
      case "edit":
        return file ? `Editing ${file}` : "Editing files";
      case "read":
        return file ? `Reading ${file}` : "Reading files";
      case "search": {
        const query = text("pattern") || text("query") || text("url");
        return query ? `Searching for ${this.clip(query)}` : "Searching";
      }
      case "agent":
        return "Coordinating subagents";
      default:
        return `Using ${part.name}`;
    }
  }

  private changesOf(part: ToolPart): TurnFileChange[] {
    const input = part.input;
    const path = typeof input.file_path === "string" ? input.file_path : "";
    if (part.name === "Edit" || part.name === "MultiEdit") {
      if (!path) return [];
      const edits = Array.isArray(input.edits)
        ? (input.edits as Record<string, unknown>[])
        : [input];
      let added = 0;
      let removed = 0;
      for (const edit of edits) {
        for (const chunk of diffService.lines(
          String(edit?.old_string ?? ""),
          String(edit?.new_string ?? ""),
        )) {
          if (chunk.added) added += this.lineCount(chunk.value);
          if (chunk.removed) removed += this.lineCount(chunk.value);
        }
      }
      return [{ path, action: "edited", added, removed }];
    }
    if (part.name === "Write") return path ? [{ path, action: "written" }] : [];
    if (part.name === "Patch" && Array.isArray(input.changes)) {
      return (input.changes as Record<string, any>[]).flatMap((change) => {
        if (typeof change?.path !== "string" || !change.path) return [];
        const type =
          typeof change.kind === "string" ? change.kind : change.kind?.type;
        const action: TurnFileChange["action"] =
          type === "add" ? "added" : type === "delete" ? "deleted" : "edited";
        return [
          { path: change.path, action, ...this.unifiedDiffCounts(change.diff) },
        ];
      });
    }
    return [];
  }

  /** Counts only what a unified diff states; other payloads give no numbers. */
  private unifiedDiffCounts(diff: unknown): {
    added?: number;
    removed?: number;
  } {
    if (typeof diff !== "string" || !/^@@/m.test(diff)) return {};
    let added = 0;
    let removed = 0;
    let inHunk = false;
    for (const line of diff.split("\n")) {
      if (line.startsWith("@@")) inHunk = true;
      else if (inHunk && line.startsWith("+")) added++;
      else if (inHunk && line.startsWith("-")) removed++;
    }
    return { added, removed };
  }

  private merge(
    previous: TurnFileChange,
    next: TurnFileChange,
  ): TurnFileChange {
    const counted = previous.added !== undefined && next.added !== undefined;
    // A file created this turn stays "added" however often it is then edited.
    const action =
      previous.action === "added" && next.action !== "deleted"
        ? "added"
        : next.action;
    return {
      path: previous.path,
      action,
      ...(counted
        ? {
            added: previous.added! + next.added!,
            removed: previous.removed! + next.removed!,
          }
        : {}),
    };
  }

  private lineCount(value: string): number {
    return value.replace(/\n$/, "").split("\n").length;
  }

  private fileName(path: string): string {
    return path.split("/").filter(Boolean).at(-1) ?? "";
  }

  private clip(value: string, max = 48): string {
    const line = value.trim().split("\n")[0];
    return line.length > max ? `${line.slice(0, max - 1)}…` : line;
  }
}

export const turnInsightService = new TurnInsightService();
