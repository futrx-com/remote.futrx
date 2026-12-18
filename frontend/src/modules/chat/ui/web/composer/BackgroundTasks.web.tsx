import { AgentToolList } from "@/modules/chat/ui/web/messages/CollaborationCard.web.tsx";
import { useEffect, useState } from "react";
import {
  Bot,
  Terminal,
  ChevronDown,
  Loader,
  Check,
  AlertCircle,
  Clock,
} from "@/core/ui/web/icons.web.tsx";
import type { BackgroundTask } from "@/modules/chat/models/backgroundTask.ts";

function elapsed(task: BackgroundTask, now: number) {
  if (task.status === "unknown") return "—";
  const seconds = Math.max(
    0,
    Math.floor(((task.endedAt ?? now) - task.startedAt) / 1000),
  );
  return (
    Math.floor(seconds / 60) +
    "m " +
    String(seconds % 60).padStart(2, "0") +
    "s"
  );
}

function TaskRow({
  task,
  now,
  chatId,
}: {
  chatId?: string;
  task: BackgroundTask;
  now: number;
}) {
  const [open, setOpen] = useState(false);
  const agent = task.kind === "subagent";
  const Icon =
    task.status === "running"
      ? Loader
      : task.status === "completed"
        ? Check
        : AlertCircle;
  const color =
    task.status === "running"
      ? "text-accent-blue"
      : task.status === "completed"
        ? "text-accent-green"
        : task.status === "failed"
          ? "text-accent-red"
          : "text-accent-yellow";
  return (
    <div className="border-t border-line">
      <button
        type="button"
        className="flex w-full items-center gap-2.5 px-3 py-2 text-left hover:bg-tint"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        <Icon
          className={`h-4 w-4 flex-none ${color} ${task.status === "running" ? "animate-spin" : ""}`}
        />
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[13px] font-medium text-ink-100">
            {task.title}
          </span>
          <span className="flex items-center gap-1.5 text-[11px] text-ink-400">
            {agent ? (
              <Bot className="h-3.5 w-3.5" />
            ) : (
              <Terminal className="h-3.5 w-3.5" />
            )}
            {agent ? "Subagent" : task.kind === "shell" ? "Shell" : "Task"} ·{" "}
            <span className={`capitalize ${color}`}>{task.status}</span>
            {task.tools?.length
              ? " · " +
                task.tools.length +
                (task.tools.length === 1 ? " tool" : " tools")
              : null}
          </span>
        </span>
        <span className="text-[11px] tabular-nums text-ink-400">
          {elapsed(task, now)}
        </span>
        <span className="rounded-md border border-line px-2 py-1 text-[11px] text-ink-200">
          {open
            ? "Hide"
            : task.kind === "shell" && task.details
              ? "Logs"
              : "View"}
        </span>
      </button>
      {open && (
        <div className="mx-3 mb-2 overflow-hidden rounded-lg bg-inset p-3 text-xs text-ink-200">
          <p className="break-words">{task.title}</p>
          {task.status === "unknown" && (
            <p className="mt-1 text-accent-yellow">
              The harness hasn’t confirmed the outcome.
            </p>
          )}
          {agent &&
            (task.tools?.length ? (
              <div className="mt-2">
                <AgentToolList tools={task.tools} chatId={chatId} />
              </div>
            ) : (
              <p className="mt-2 text-ink-400">
                {task.status === "running"
                  ? "No tool calls reported yet."
                  : "No tool calls were recorded for this subagent."}
              </p>
            ))}
          {task.details && (
            <pre className="mt-2 whitespace-pre-wrap break-words font-mono text-[11px]">
              {task.details}
            </pre>
          )}
        </div>
      )}
    </div>
  );
}

export function BackgroundTasks({
  tasks,
  chatId,
}: {
  chatId?: string;
  tasks: BackgroundTask[];
}) {
  const [collapsed, setCollapsed] = useState(false);
  const [now, setNow] = useState(Date.now);
  const count = tasks.filter((task) => task.status === "running").length;
  useEffect(() => {
    if (!count || collapsed) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [count, collapsed]);
  if (!tasks.length) return null;
  const label = tasks.some((t) => t.kind === "subagent")
    ? "Agent activity"
    : "Background tasks";
  const firstEarlier = tasks.findIndex((t) => t.earlier);
  const latest = firstEarlier > 0 ? tasks.slice(0, firstEarlier) : tasks;
  const summary = count
    ? count + " running"
    : latest.some((t) => t.status === "unknown")
      ? "Unknown"
      : latest.some((t) => t.status === "failed")
        ? "Failed"
        : latest.every((t) => t.status === "completed")
          ? "Completed"
          : "Finished";
  return (
    <section
      aria-label={label}
      className="mx-3 mb-2 overflow-hidden rounded-xl border border-line bg-surface"
    >
      <button
        type="button"
        aria-expanded={!collapsed}
        className="flex w-full items-center gap-2 px-3 py-2 text-[12px] font-medium text-ink-100 hover:bg-tint"
        onClick={() => setCollapsed(!collapsed)}
      >
        <Clock className="h-4 w-4 text-ink-300" />
        {label}
        <span
          className="rounded-full bg-tint-strong px-2 py-0.5 text-[11px] text-ink-300"
          aria-live="polite"
        >
          {summary}
        </span>
        <ChevronDown
          className={`ml-auto h-4 w-4 ${collapsed ? "" : "rotate-180"}`}
        />
      </button>
      {!collapsed && (
        <div className="max-h-[min(30dvh,18rem)] overflow-y-auto overscroll-contain">
          {tasks.map((task, i) => (
            <div key={task.id}>
              {i === firstEarlier && (
                <div className="border-t border-line bg-tint px-3 py-1 text-[11px] text-ink-400">
                  Earlier subagents
                </div>
              )}
              <TaskRow task={task} now={now} chatId={chatId} />
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
