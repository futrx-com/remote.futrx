import type { ChatEvent } from "@/modules/chat/models/chat.ts";
import type {
  BackgroundActivity,
  BackgroundTask,
  AgentTool,
} from "@/modules/chat/models/backgroundTask.ts";

function text(value: unknown) {
  return typeof value === "string" ? value : "";
}

function status(value?: string): BackgroundTask["status"] {
  switch (value) {
    case "running":
    case "inProgress":
    case "pendingInit":
      return "running";
    case "failed":
    case "completed":
      return value;
    case "interrupted":
    case "stopped":
    case "cancelled":
    case "canceled":
      return "stopped";
    default:
      return "unknown";
  }
}

function childDetails(data: Record<string, unknown>) {
  const states = data.agentsStates;
  if (!states || typeof states !== "object") return "";
  return Object.values(states)
    .map((agent) => text(agent?.message))
    .filter(Boolean)
    .join("\n");
}

type ToolStart = Extract<ChatEvent, { type: "tool_use_start" }>;
type ToolEnd = Extract<ChatEvent, { type: "tool_use_end" }>;

function toolRecord(
  call: ToolStart,
  end: ToolEnd | undefined,
  active: boolean,
): AgentTool {
  return {
    id: call.id,
    name: call.name,
    input: call.input,
    startedAt: call.t,
    completedAt: end?.t,
    durationMs: end ? Math.max(0, end.t - call.t) : undefined,
    status: end
      ? end.isError
        ? "failed"
        : "completed"
      : active
        ? "running"
        : "unknown",
    isError: !!end?.isError,
    output: end?.output,
    outputRef: end?.outputRef,
    outputBytes: end?.outputBytes,
  };
}

// An Agent result can acknowledge a launch before the agent finishes. Join
// by the native ID, never by title or the order of parallel tool calls.
function attachDelegations(
  jobs: Map<string, BackgroundTask>,
  calls: ToolStart[],
  ends: Map<string, ToolEnd>,
  live: boolean,
) {
  const children = new Map<string, ToolStart[]>();
  const byAgent = new Map<string, BackgroundTask>();
  const byCall = new Map<string, BackgroundTask>();
  for (const task of jobs.values()) {
    if (task.kind !== "subagent") continue;
    byAgent.set(task.id.split(":")[0], task);
    if (task.toolUseId) byCall.set(task.toolUseId, task);
  }
  for (const call of calls) {
    if (!call.parentToolUseId) continue;
    const list = children.get(call.parentToolUseId) ?? [];
    list.push(call);
    children.set(call.parentToolUseId, list);
  }
  for (const call of calls) {
    if (!["Agent", "Task", "invoke_subagent"].includes(call.name)) continue;
    const end = ends.get(call.id);
    const background =
      byCall.get(call.id) ??
      (end?.agentId ? byAgent.get(end.agentId) : undefined);
    const asyncLaunch = call.input?.run_in_background === true;
    const title =
      text(call.input?.description) ||
      text(call.input?.subagent_type) ||
      "Subagent";
    const id = "agent:" + call.id;
    const resolved = end && (!asyncLaunch || end.isError);
    const task: BackgroundTask = background ?? {
      id,
      kind: "subagent",
      title,
      startedAt: call.t,
      status: resolved
        ? end.isError
          ? "failed"
          : "completed"
        : end
          ? "unknown"
          : "running",
      endedAt: resolved ? end.t : undefined,
      details: resolved ? (end.output ?? "") : "",
    };
    task.tools = (children.get(call.id) ?? []).map((child) =>
      toolRecord(child, ends.get(child.id), live && task.status === "running"),
    );
    if (!background) jobs.set(id, task);
  }
}

// Codex may report a spawn and receiver states without sending the child's
// full thread. A successful spawn alone does not establish a successful child.
function receivers(
  jobs: Map<string, BackgroundTask>,
  e: Extract<ChatEvent, { type: "collaboration" }>,
) {
  const states = e.data?.agentsStates;
  const ids = e.data?.receiverThreadIds;
  if (!Array.isArray(ids)) return;
  for (const receiver of ids) {
    if (typeof receiver !== "string" || !receiver) continue;
    const id = "subagent:" + receiver;
    const prior = jobs.get(id);
    const state =
      states && typeof states === "object"
        ? Reflect.get(states, receiver)
        : undefined;
    if (!state && !/^spawn_?agent$/i.test(e.name ?? "")) continue;
    if (prior?.tools || (!state && prior)) continue;
    const outcome = state
      ? status(state.status)
      : e.status === "failed"
        ? "failed"
        : "running";
    jobs.set(id, {
      id,
      kind: "subagent",
      title: prior?.title || text(e.data?.prompt) || "Subagent",
      status: outcome,
      startedAt: prior?.startedAt ?? e.t,
      endedAt: outcome === "running" ? undefined : e.t,
      details: text(state?.message),
    });
  }
}

function turnActivity(events: ChatEvent[], live: boolean): BackgroundActivity {
  const jobs = new Map<string, BackgroundTask>();
  const calls: ToolStart[] = [];
  const ends = new Map<string, ToolEnd>();
  let waiting = false;
  let finished = false;
  for (const e of events) {
    if (e.type === "tool_use_start") calls.push(e);
    if (e.type === "tool_use_end") ends.set(e.id, e);
    if (e.type === "complete" || e.type === "error") {
      finished = true;
      waiting = false;
    }
    if (e.type === "system" && e.subtype === "background_wait") waiting = true;
    if (
      e.type === "assistant_text" ||
      e.type === "thinking" ||
      (e.type === "tool_use_start" && !e.parentToolUseId) ||
      e.type === "interaction_request" ||
      (e.type === "system" &&
        e.subtype === "status" &&
        e.status === "requesting")
    )
      waiting = false;
    if (e.type === "collaboration" && e.data?.type !== "subagentThread") {
      receivers(jobs, e);
      continue;
    }
    const child = e.type === "collaboration";
    if (!child && !(e.type === "system" && e.subtype === "background_task"))
      continue;
    const data = e.data ?? {};
    const id = child ? e.id : text(data.id);
    if (!id) continue;
    const previous = jobs.get(id);
    const state = status(e.status);
    const kind = child
      ? "subagent"
      : data.kind === "subagent" || data.kind === "shell"
        ? data.kind
        : (previous?.kind ?? "task");
    const title = child ? e.name : text(data.title);
    const details = child
      ? childDetails(data)
      : [
          text(data.model),
          typeof data.tokens === "number"
            ? data.tokens.toLocaleString() + " tokens"
            : "",
          text(data.activity),
          text(data.output),
        ]
          .filter(Boolean)
          .join("\n");
    jobs.set(id, {
      id,
      kind,
      title: title || previous?.title || "Background task",
      status: state,
      startedAt:
        typeof data.startedAt === "number"
          ? data.startedAt
          : (previous?.startedAt ?? e.t),
      endedAt: state === "running" || state === "unknown" ? undefined : e.t,
      details: details || previous?.details || "",
      toolUseId: text(data.toolUseId),
      tools: child
        ? Array.isArray(data.tools)
          ? data.tools
          : (previous?.tools ?? [])
        : undefined,
    });
  }
  attachDelegations(jobs, calls, ends, live && !finished);
  const tasks = [...jobs.values()];
  if (!live || finished)
    for (const task of tasks)
      if (task.status === "running") task.status = "unknown";
  return {
    tasks,
    waiting: live && waiting && tasks.some((t) => t.status === "running"),
  };
}

// IDs belong to one prompt. Keep earlier delegations inspectable without
// allowing them to change the current turn's waiting indicator.
export function backgroundActivity(
  events: ChatEvent[],
  live: boolean,
): BackgroundActivity {
  let end = events.length;
  let current: BackgroundActivity | undefined;
  while (end > 0) {
    let start = end - 1;
    while (start > 0 && events[start].type !== "user") start--;
    const turn = turnActivity(events.slice(start, end), !current && live);
    const key = events[start].seq ?? events[start].t;
    for (const task of turn.tasks) task.id = key + ":" + task.id;
    if (!current) current = turn;
    else
      for (const task of turn.tasks)
        if (task.kind === "subagent")
          current.tasks.push({ ...task, earlier: true });
    end = start;
  }
  return current ?? { tasks: [], waiting: false };
}
