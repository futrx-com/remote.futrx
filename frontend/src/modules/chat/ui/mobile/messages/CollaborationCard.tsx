import type { AgentTool as SubagentTool } from "@/modules/chat/models/backgroundTask.ts";
import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage.ts";
import { useState } from "react";
import { ChevronDown, ChevronRight, Loader } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Markdown } from "@/modules/chat/ui/mobile/markdown/Markdown.tsx";
import { CodeBlock } from "@/modules/chat/ui/mobile/tool-calls/CodeBlock.tsx";
import { useTranscriptContent } from "@/modules/chat/hooks/useTranscriptContent.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

type CollaborationPart = Extract<
  AssistantMessagePart,
  { kind: "collaboration" }
>;
export function CollaborationCard({
  part,
  chatId,
  cwd,
}: {
  part: CollaborationPart;
  chatId?: string;
  cwd?: string;
}) {
  const states = isObject(part.data.agentsStates) ? part.data.agentsStates : {};
  const isSubagentThread = part.data.type === "subagentThread";
  const receivers = Array.isArray(part.data.receiverThreadIds)
    ? part.data.receiverThreadIds.filter(
        (item): item is string => typeof item === "string",
      )
    : [];
  const tools = subagentTools(part.data.tools);
  const toolCount =
    typeof part.data.toolCount === "number"
      ? part.data.toolCount
      : tools.length;
  const failedToolCount =
    typeof part.data.failedToolCount === "number"
      ? part.data.failedToolCount
      : tools.filter((tool) => tool.isError).length;
  const label = part.name || "Subagent orchestration";
  const status = part.status || "inProgress";
  const [expanded, setExpanded] = useState(() => !isTerminalStatus(status));
  return (
    <Div className="my-2 overflow-hidden rounded-xl border border-line bg-surface">
      <Div className="bg-tint">
        <Button
          accessibilityState={{ expanded: expanded }}
          onClick={() => setExpanded((current) => !current)}
          className="flex w-full items-center gap-2 px-3 py-2 text-left"
        >
          {expanded ? (
            <IcoOf
              as={ChevronDown}
              className="h-3.5 w-3.5 flex-none text-ink-300"
            />
          ) : (
            <IcoOf
              as={ChevronRight}
              className="h-3.5 w-3.5 flex-none text-ink-300"
            />
          )}
          <Div className="min-w-0 flex-1">
            <Div className="text-[12px] font-semibold text-ink-100">
              {label}
            </Div>
            {receivers.length > 0 && (
              <Div className="mt-0.5 truncate font-mono text-[10px] text-ink-400">
                {receivers.map(shortThreadID).join(", ")}
              </Div>
            )}
          </Div>
          <Span className="flex-none rounded-full border border-line-strong px-2 py-0.5 text-[10px] text-ink-300">
            {statusLabel(status)}
          </Span>
        </Button>
      </Div>
      {expanded && (
        <Div className="space-y-2 border-t border-line p-3">
          {typeof part.data.prompt === "string" && (
            <Span className="text-[12px] leading-relaxed text-ink-300">
              {part.data.prompt}
            </Span>
          )}
          {isSubagentThread && tools.length > 0 && (
            <SubagentTools
              tools={tools}
              toolCount={toolCount}
              failedToolCount={failedToolCount}
              chatId={chatId}
            />
          )}
          {Object.entries(states).length === 0 ? (
            <Span className="text-[11px] text-ink-400">
              {emptyStateMessage(status)}
            </Span>
          ) : (
            Object.entries(states).map(([threadId, value]) => {
              const state = isObject(value) ? value : {};
              return (
                <Div
                  key={threadId}
                  className="rounded-control border border-line bg-canvas px-2.5 py-2"
                >
                  <Div className="flex items-center justify-between gap-2">
                    <Span className="truncate font-mono text-[10px] text-ink-300">
                      {threadId}
                    </Span>
                    <Span className="text-[10px] text-ink-400">
                      {typeof state.status === "string"
                        ? state.status
                        : "unknown"}
                    </Span>
                  </Div>
                  {typeof state.message === "string" && state.message && (
                    <SubagentMessage
                      message={state.message}
                      messageRef={
                        typeof state.messageRef === "string"
                          ? state.messageRef
                          : undefined
                      }
                      messageBytes={
                        typeof state.messageBytes === "number"
                          ? state.messageBytes
                          : undefined
                      }
                      chatId={chatId}
                      cwd={cwd}
                    />
                  )}
                  {isSubagentThread &&
                    !(typeof state.message === "string" && state.message) && (
                      <Div className="mt-2 text-[11px] text-ink-400">
                        {status === "inProgress" || status === "idle"
                          ? "Working…"
                          : "No final report was provided."}
                      </Div>
                    )}
                </Div>
              );
            })
          )}
        </Div>
      )}
    </Div>
  );
}

function SubagentTools({
  tools,
  toolCount,
  failedToolCount,
  chatId,
}: {
  tools: SubagentTool[];
  toolCount: number;
  failedToolCount: number;
  chatId?: string;
}) {
  const { plural } = useTextFormat();

  const [expanded, setExpanded] = useState(false);
  const toolNames = unique(tools.map((tool) => tool.name));
  return (
    <Div className="overflow-hidden rounded-control border border-line bg-canvas">
      <Button
        accessibilityState={{ expanded: expanded }}
        onClick={() => setExpanded((current) => !current)}
        className="flex w-full items-center gap-2 px-2.5 py-2 text-left"
      >
        {expanded ? (
          <IcoOf as={ChevronDown} className="h-3 w-3 flex-none text-ink-400" />
        ) : (
          <IcoOf as={ChevronRight} className="h-3 w-3 flex-none text-ink-400" />
        )}
        <Span className="text-[11px] font-medium text-ink-300">
          {toolCount} {plural(toolCount, "tool")} used
        </Span>
        <Span className="min-w-0 flex-1 truncate text-[10px] text-ink-400">
          {toolNames.join(", ")}
        </Span>
        {failedToolCount > 0 && (
          <Span className="flex-none text-[10px] text-accent-red">
            {failedToolCount} failed
          </Span>
        )}
      </Button>
      {expanded && <AgentToolList tools={tools} chatId={chatId} />}
    </Div>
  );
}

export function AgentToolList({
  tools,
  chatId,
}: {
  tools: SubagentTool[];
  chatId?: string;
}) {
  return (
    <Div className="divide-y divide-line border-t border-line bg-inset">
      {subagentTools(tools).map((tool, index) => (
        <SubagentToolDetails
          key={tool.id || `${tool.name}-${index}`}
          tool={tool}
          index={index}
          chatId={chatId}
        />
      ))}
    </Div>
  );
}

function SubagentToolDetails({
  tool,
  index,
  chatId,
}: {
  tool: SubagentTool;
  index: number;
  chatId?: string;
}) {
  const { formatElapsed } = useTimeFormat();

  const [expanded, setExpanded] = useState(false);
  const response = useTranscriptContent({
    chatId,
    content: tool.output,
    contentRef: tool.outputRef,
    contentBytes: tool.outputBytes,
  });
  const hasDetails =
    tool.input !== undefined ||
    tool.output !== undefined ||
    tool.outputRef !== undefined;
  const timing = toolTiming(formatElapsed, tool);
  const command =
    isObject(tool.input) && typeof tool.input.command === "string"
      ? tool.input.command
      : "";
  const preview =
    isObject(tool.input) &&
    tool.input.truncated === true &&
    typeof tool.input.preview === "string"
      ? tool.input.preview
      : "";
  const fullInput = useTranscriptContent({
    chatId,
    content: preview,
    contentRef:
      preview &&
      isObject(tool.input) &&
      typeof tool.input.contentRef === "string"
        ? tool.input.contentRef
        : undefined,
  });

  return (
    <Div>
      <Button
        disabled={!hasDetails}
        accessibilityState={{ expanded: hasDetails ? expanded : undefined }}
        onClick={() => {
          if (!hasDetails) return;
          if (!expanded && response.canExpand && !response.disabled)
            void response.load();
          if (!expanded && fullInput.canExpand && !fullInput.disabled)
            void fullInput.load();
          setExpanded((current) => !current);
        }}
        className="flex w-full items-center gap-2 px-3 py-1.5 text-left"
      >
        {hasDetails ? (
          expanded ? (
            <IcoOf
              as={ChevronDown}
              className="h-3 w-3 flex-none text-ink-400"
            />
          ) : (
            <IcoOf
              as={ChevronRight}
              className="h-3 w-3 flex-none text-ink-400"
            />
          )
        ) : (
          <Span className="h-3 w-3 flex-none" />
        )}
        <Span className="w-4 flex-none text-right font-mono text-[9px] text-ink-500">
          {index + 1}
        </Span>
        <Span className="min-w-0 flex-1 truncate font-mono text-[11px] text-ink-200">
          {command || tool.name}
        </Span>
        {timing.label && (
          <Span className="flex-none font-mono text-[9px] text-ink-500">
            {timing.label}
          </Span>
        )}
        {response.loading && (
          <Div className="animate-spin">
            <IcoOf
              as={Loader}
              className="h-3 w-3 flex-none animate-spin text-ink-400"
            />
          </Div>
        )}
        <Span
          className={`flex-none text-[10px] ${tool.isError ? "text-accent-red" : "text-ink-400"}`}
        >
          {tool.isError ? "failed" : statusLabel(tool.status)}
        </Span>
      </Button>
      {expanded && hasDetails && (
        <Div className="divide-y divide-line border-t border-line bg-canvas">
          {tool.input !== undefined && (
            <Div>
              <Div className="bg-tint px-3 py-1 text-[10px] font-medium text-ink-400">
                {command ? "Command" : "Input"}
              </Div>
              <Span className="p-3 font-mono text-[12px]">
                {command || fullInput.content || formatToolInput(tool.input)}
              </Span>
              {fullInput.error && (
                <Span className="text-accent-red">{fullInput.error}</Span>
              )}
            </Div>
          )}
          {(tool.output !== undefined || tool.outputRef !== undefined) && (
            <Div>
              <Div className="bg-tint px-3 py-1 text-[10px] font-medium text-ink-400">
                Output
              </Div>
              {response.content !== undefined && (
                <CodeBlock text={response.content} />
              )}
              {response.error && (
                <Div className="px-3 py-2 text-[10px] text-accent-red">
                  {response.error}
                </Div>
              )}
            </Div>
          )}
        </Div>
      )}
    </Div>
  );
}

function SubagentMessage({
  message,
  messageRef,
  messageBytes,
  chatId,
  cwd,
}: {
  message: string;
  messageRef?: string;
  messageBytes?: number;
  chatId?: string;
  cwd?: string;
}) {
  const response = useTranscriptContent({
    chatId,
    content: message,
    contentRef: messageRef,
    contentBytes: messageBytes,
  });
  return (
    <Div className="text-ink-100 mt-2 text-[12px] leading-relaxed text-ink-200">
      <Markdown chatId={chatId} cwd={cwd}>
        {response.content ?? message}
      </Markdown>
      {response.canExpand && (
        <Div className="mt-2 flex items-center gap-2 text-[10px]">
          <Button
            disabled={response.disabled}
            onClick={() => void response.load()}
            className="text-accent-blue"
          >
            {response.label}
          </Button>
          {response.error && (
            <Span className="text-accent-red">{response.error}</Span>
          )}
        </Div>
      )}
    </Div>
  );
}

function statusLabel(status: string): string {
  return status === "turnEnded" ? "turn ended" : status;
}

function isTerminalStatus(status: string): boolean {
  return [
    "completed",
    "failed",
    "interrupted",
    "cancelled",
    "canceled",
    "turnEnded",
  ].includes(status);
}

function emptyStateMessage(status: string): string {
  if (status === "inProgress") return "Waiting for subagent status…";
  if (status === "turnEnded") {
    return "The turn ended before the provider reported a final subagent status.";
  }
  return "No final subagent status was reported.";
}

function shortThreadID(threadID: string): string {
  return threadID.length > 16
    ? `${threadID.slice(0, 8)}…${threadID.slice(-4)}`
    : threadID;
}

function unique(values: string[]): string[] {
  return [...new Set(values)];
}

function subagentTools(value: unknown): SubagentTool[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((item) => {
    if (!isObject(item)) return [];
    return [
      {
        id: typeof item.id === "string" ? item.id : "",
        name: typeof item.name === "string" && item.name ? item.name : "Tool",
        status:
          typeof item.status === "string" && item.status
            ? item.status
            : "unknown",
        isError: item.isError === true,
        input: item.input,
        output: typeof item.output === "string" ? item.output : undefined,
        outputRef:
          typeof item.outputRef === "string" ? item.outputRef : undefined,
        outputBytes:
          typeof item.outputBytes === "number" ? item.outputBytes : undefined,
        startedAt:
          typeof item.startedAt === "number" ? item.startedAt : undefined,
        completedAt:
          typeof item.completedAt === "number" ? item.completedAt : undefined,
        durationMs:
          typeof item.durationMs === "number" ? item.durationMs : undefined,
      },
    ];
  });
}

function formatToolInput(input: unknown): string {
  if (typeof input === "string") return input;
  return JSON.stringify(input, null, 2) ?? String(input);
}

function toolTiming(
  formatElapsed: ReturnType<typeof useTimeFormat>["formatElapsed"],
  tool: SubagentTool,
): { label: string; title?: string } {
  const timestamps = [
    tool.startedAt === undefined
      ? ""
      : `Started ${new Date(tool.startedAt).toLocaleString()}`,
    tool.completedAt === undefined
      ? ""
      : `Completed ${new Date(tool.completedAt).toLocaleString()}`,
  ]
    .filter(Boolean)
    .join(" · ");
  if (tool.durationMs === undefined)
    return { label: "", title: timestamps || undefined };
  return {
    label: formatElapsed(tool.durationMs),
    title: timestamps || undefined,
  };
}

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
