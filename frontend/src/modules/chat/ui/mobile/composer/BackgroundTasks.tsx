import { useEffect, useState } from "react";
import { Pressable, ScrollView, Text, View } from "react-native";
import {
  AlertCircle,
  Bot,
  Check,
  ChevronDown,
  Clock,
  Loader,
  Terminal,
} from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { AgentToolList } from "@/modules/chat/ui/mobile/messages/CollaborationCard";
import type { BackgroundTask } from "@/modules/chat/models/backgroundTask";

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
  task: BackgroundTask;
  now: number;
  chatId?: string;
}) {
  const t = useTheme();
  const [open, setOpen] = useState(false);
  const agent = task.kind === "subagent";
  const Status =
    task.status === "running"
      ? Loader
      : task.status === "completed"
        ? Check
        : AlertCircle;
  const color =
    task.status === "running"
      ? t.link
      : task.status === "failed"
        ? t.error
        : t.muted;
  const Kind = agent ? Bot : Terminal;
  return (
    <View className="border-t" style={{ borderColor: t.line }}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        className="flex-row items-center gap-2.5 px-3 py-2 active:opacity-70"
        onPress={() => setOpen(!open)}
      >
        <Status size={16} color={color} />
        <View className="flex-1">
          <Text
            numberOfLines={1}
            className="font-medium"
            style={{ color: t.text, fontSize: 13 }}
          >
            {task.title}
          </Text>
          <View className="flex-row items-center gap-1.5">
            <Kind size={13} color={t.subtle} />
            <Text style={{ color: t.subtle, fontSize: 11 }}>
              {agent ? "Subagent" : task.kind === "shell" ? "Shell" : "Task"} ·{" "}
              <Text style={{ color }}>{task.status}</Text>
              {task.tools?.length
                ? ` · ${task.tools.length} ${task.tools.length === 1 ? "tool" : "tools"}`
                : ""}
            </Text>
          </View>
        </View>
        <Text style={{ color: t.subtle, fontSize: 11 }}>
          {elapsed(task, now)}
        </Text>
        <Text
          className="rounded-md border px-2 py-1"
          style={{ color: t.muted, borderColor: t.line, fontSize: 11 }}
        >
          {open
            ? "Hide"
            : task.kind === "shell" && task.details
              ? "Logs"
              : "View"}
        </Text>
      </Pressable>
      {open && (
        <View
          className="mx-3 mb-2 rounded-lg p-3"
          style={{ backgroundColor: t.tint }}
        >
          <Text style={{ color: t.muted, fontSize: 12 }}>{task.title}</Text>
          {task.status === "unknown" && (
            <Text className="mt-1" style={{ color: t.error, fontSize: 12 }}>
              The harness hasn’t confirmed the outcome.
            </Text>
          )}
          {agent &&
            (task.tools?.length ? (
              <View className="mt-2">
                <AgentToolList tools={task.tools} chatId={chatId} />
              </View>
            ) : (
              <Text className="mt-2" style={{ color: t.subtle, fontSize: 12 }}>
                {task.status === "running"
                  ? "No tool calls reported yet."
                  : "No tool calls were recorded for this subagent."}
              </Text>
            ))}
          {!!task.details && (
            <Text
              selectable
              className="mt-2 font-mono"
              style={{ color: t.muted, fontSize: 11 }}
            >
              {task.details}
            </Text>
          )}
        </View>
      )}
    </View>
  );
}

export function BackgroundTasks({
  tasks,
  chatId,
}: {
  tasks: BackgroundTask[];
  chatId?: string;
}) {
  const t = useTheme();
  const [collapsed, setCollapsed] = useState(false);
  const [now, setNow] = useState(Date.now);
  const count = tasks.filter((task) => task.status === "running").length;
  useEffect(() => {
    if (!count || collapsed) return;
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, [count, collapsed]);
  if (!tasks.length) return null;
  const label = tasks.some((task) => task.kind === "subagent")
    ? "Agent activity"
    : "Background tasks";
  const firstEarlier = tasks.findIndex((task) => task.earlier);
  const latest = firstEarlier > 0 ? tasks.slice(0, firstEarlier) : tasks;
  const summary = count
    ? count + " running"
    : latest.some((task) => task.status === "unknown")
      ? "Unknown"
      : latest.some((task) => task.status === "failed")
        ? "Failed"
        : latest.every((task) => task.status === "completed")
          ? "Completed"
          : "Finished";
  return (
    <View
      accessibilityLabel={label}
      className="mx-3 mb-2 overflow-hidden rounded-xl border"
      style={{ borderColor: t.line, backgroundColor: t.raised }}
    >
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: !collapsed }}
        className="flex-row items-center gap-2 px-3 py-2 active:opacity-70"
        onPress={() => setCollapsed(!collapsed)}
      >
        <Clock size={16} color={t.muted} />
        <Text className="font-medium" style={{ color: t.text, fontSize: 12 }}>
          {label}
        </Text>
        <Text
          className="rounded-full px-2 py-0.5"
          style={{ color: t.muted, backgroundColor: t.tint, fontSize: 11 }}
        >
          {summary}
        </Text>
        <View
          className="ml-auto"
          style={{ transform: [{ rotate: collapsed ? "0deg" : "180deg" }] }}
        >
          <ChevronDown size={16} color={t.muted} />
        </View>
      </Pressable>
      {!collapsed && (
        <ScrollView style={{ maxHeight: 220 }} nestedScrollEnabled>
          {tasks.map((task, index) => (
            <View key={task.id}>
              {index === firstEarlier && (
                <Text
                  className="border-t px-3 py-1"
                  style={{
                    color: t.subtle,
                    borderColor: t.line,
                    backgroundColor: t.tint,
                    fontSize: 11,
                  }}
                >
                  Earlier subagents
                </Text>
              )}
              <TaskRow task={task} now={now} chatId={chatId} />
            </View>
          ))}
        </ScrollView>
      )}
    </View>
  );
}
