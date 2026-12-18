import {
  LiveRun,
  TurnEnter,
  RunChevron,
  MotionPreference,
} from "@/modules/chat/ui/mobile/RunMotion";
import { useTurnInsights } from "@/modules/chat/hooks/useTurnInsights";
import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation";
import { useEffect, useRef, useState } from "react";
import { useChatJumpRequest } from "@/modules/chat/hooks/useChatJumpRequest";
import {
  Pressable,
  ScrollView,
  Text,
  TextInput,
  View,
  Platform,
  Linking,
  useWindowDimensions,
} from "react-native";
import * as Clipboard from "expo-clipboard";
import type {
  AssistantMessagePart,
  ChatMessageBlock,
} from "@/modules/chat/models/chatMessage";
import type { ChatInteractionQuestion } from "@/modules/chat/models/chatInteraction";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";
import { Action, Icon, Row, Tool, useTheme } from "@/core/ui/mobile/Controls";

export function Markdown({ value }: { value: string }) {
  const t = useTheme();
  return (
    <View className="gap-2">
      {value.split("```").map((chunk, i) => {
        if (i % 2) {
          const line = chunk.indexOf("\n");
          const code = line < 0 ? chunk : chunk.slice(line + 1);
          return (
            <View
              key={i}
              className="rounded-lg border overflow-hidden"
              style={{ borderColor: t.line, backgroundColor: t.surface }}
            >
              <View
                className="h-9 border-b flex-row items-center pl-3.5 pr-1"
                style={{
                  borderColor: t.line,
                  backgroundColor: "rgba(255,255,255,.025)",
                }}
              >
                <Text
                  className="flex-1 text-[12px]"
                  style={{
                    fontFamily: Platform.OS === "ios" ? "Menlo" : "monospace",
                    color: t.subtle,
                  }}
                >
                  {line < 0 ? "" : chunk.slice(0, line)}
                </Text>
                <Tool
                  name="Copy"
                  label="Copy code"
                  onPress={() => void Clipboard.setStringAsync(code)}
                />
              </View>
              <ScrollView horizontal nestedScrollEnabled>
                <Text
                  selectable
                  className="p-3 text-[12px] leading-5"
                  style={{
                    color: t.text,
                    fontFamily: Platform.OS === "ios" ? "Menlo" : "monospace",
                  }}
                >
                  {code.trimEnd()}
                </Text>
              </ScrollView>
            </View>
          );
        }
        if (!chunk.trim()) return null;
        return (
          <Text
            selectable
            key={i}
            className="font-sans text-[15px] leading-6"
            style={{ color: t.text }}
          >
            {chunk
              .trim()
              .replace(/^- /gm, "• ")
              .split(
                /(\[[^\]]+\]\(https?:\/\/[^\s)]+\)|\*\*[^*]+\*\*|`[^`]+`|^#{1,4} .+$)/gm,
              )
              .map((text, index) =>
                index % 2 && text.startsWith("[") ? (
                  <Text
                    key={index}
                    accessibilityRole="link"
                    style={{ color: t.link }}
                    onPress={() =>
                      void Linking.openURL(
                        text.slice(text.indexOf("](") + 2, -1),
                      ).catch(() => {})
                    }
                  >
                    {text.slice(1, text.indexOf("]("))}
                  </Text>
                ) : index % 2 ? (
                  <Text
                    key={index}
                    className="font-semibold"
                    style={{ color: t.bright }}
                  >
                    {text.replace(/^(#{1,4} |\*\*|`)|(\*\*|`)$/g, "")}
                  </Text>
                ) : (
                  text
                ),
              )}
          </Text>
        );
      })}
    </View>
  );
}

function Interaction({
  part,
  state: s,
}: {
  part: Extract<AssistantMessagePart, { kind: "interaction" }>;
  state: WorkspaceState;
}) {
  const t = useTheme();
  const [answers, set] = useState<Record<string, string[]>>({});
  const questions = (part.input.questions ?? []) as ChatInteractionQuestion[];
  const pending = part.status === "pending";
  return (
    <View
      className="p-3 gap-3 rounded-xl border"
      style={{ backgroundColor: t.surface, borderColor: t.line }}
    >
      <Text className="font-semibold text-sm" style={{ color: t.bright }}>
        {part.method} · {part.status}
      </Text>
      {pending &&
      part.interactionKind === "user_input" &&
      Array.isArray(questions) ? (
        <>
          {questions.map((q, i) => {
            const id = q.id ?? String(i);
            const answer = (value: string) =>
              set({ ...answers, [id]: [value] });
            return (
              <View key={id} className="gap-2">
                <Text className="font-sans text-sm" style={{ color: t.text }}>
                  {q.question}
                </Text>
                {q.options?.map((option) => (
                  <Row
                    key={option.label}
                    name={
                      answers[id]?.[0] === option.label
                        ? "Check"
                        : "ChevronRight"
                    }
                    label={option.label || ""}
                    onPress={() => answer(option.label || "")}
                  />
                ))}
                <TextInput
                  className="font-sans rounded-lg h-11 px-3"
                  style={{ color: t.text, backgroundColor: t.canvas }}
                  accessibilityLabel={q.question}
                  secureTextEntry={q.isSecret}
                  value={answers[id]?.[0] ?? ""}
                  onChangeText={answer}
                />
              </View>
            );
          })}
          <Action
            label="Submit"
            disabled={!s.ready}
            onPress={() =>
              s.respond(part.id, part.method, {
                kind: "answer_questions",
                answers,
              })
            }
          />
        </>
      ) : (
        pending && (
          <>
            <Text
              selectable
              className="font-sans text-xs"
              style={{ color: t.text }}
            >
              {JSON.stringify(part.input, null, 2)}
            </Text>
            {part.interactionKind === "approval" && (
              <>
                <Action
                  label="Allow once"
                  disabled={!s.ready}
                  onPress={() =>
                    s.respond(part.id, part.method, {
                      kind: "approve",
                      scope: "once",
                    })
                  }
                />
                <Row
                  label="Decline"
                  name="X"
                  onPress={() =>
                    s.respond(part.id, part.method, { kind: "deny_approval" })
                  }
                />
              </>
            )}
          </>
        )
      )}
    </View>
  );
}
const completionTime = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
});
function Message({
  startedAt,
  block,
  state: s,
}: {
  startedAt?: number;
  block: ChatMessageBlock;
  state: WorkspaceState;
}) {
  const t = useTheme();
  const [confirm, setConfirm] = useState(false);
  const desktop = useWindowDimensions().width >= 768;
  const [expanded, expand] = useState(false);
  const { turnInsightService } = useTurnInsights();
  const { turnPresentationService: presentation } = useTurnPresentation();
  if (block.type === "error")
    return (
      <Text selectable className="text-sm font-sans" style={{ color: t.error }}>
        {block.message}
      </Text>
    );
  if (block.type === "user")
    return (
      <View className="items-end">
        <View
          className={
            desktop
              ? "max-w-[78%] px-4 py-3 rounded-[20px]"
              : "max-w-[90%] px-4 py-3 rounded-[20px]"
          }
          style={{ backgroundColor: t.raised }}
        >
          <Text
            selectable
            className="font-sans text-[15px] leading-6"
            style={{ color: t.text }}
          >
            {block.text}
          </Text>
        </View>
        <View className="flex-row items-center gap-1">
          <Text
            numberOfLines={1}
            className="shrink text-xs font-sans"
            style={{ color: t.subtle }}
          >
            {block.userEmail || s.session?.email}
          </Text>
          <Tool
            name="Copy"
            label="Copy message"
            onPress={() => void Clipboard.setStringAsync(block.text)}
          />
          <Pressable
            disabled={s.running}
            className="flex-row items-center gap-1 py-2 px-1"
            onPress={() => setConfirm(!confirm)}
          >
            <Icon name="RotateCcw" size={14} />
            <Text className="text-xs font-sans" style={{ color: t.subtle }}>
              Rewind
            </Text>
          </Pressable>
        </View>
        {confirm && (
          <View className="gap-2 p-3">
            <Text className="text-sm font-sans" style={{ color: t.text }}>
              Remove this message and all following turns?
            </Text>
            <Action
              label="Confirm rewind"
              disabled={s.running || s.busy}
              onPress={() => s.run(() => s.rewind(block.t, block.text))}
            />
          </View>
        )}
      </View>
    );
  const live =
    s.running && block === s.blocks[s.blocks.length - 1] && !block.isComplete;
  const { work, reply } = presentation.layout(block.parts);
  // A streaming tail can still be progress narration. Keep it in the log until the final reply is known.
  if (live) {
    for (const i of reply) if (block.parts[i].kind === "text") work.push(i);
    work.sort((a, b) => a - b);
  }
  const steps = work.filter((i) => block.parts[i].kind !== "turn-status");
  const counts = turnInsightService
    .tallies(block.parts)
    .map((item) => item.label)
    .join(" · ");
  function renderPart(part: AssistantMessagePart, index: number, log: boolean) {
    switch (part.kind) {
      case "text":
        return log ? (
          <Text
            selectable
            className="font-sans text-sm leading-6"
            style={{ color: t.text }}
          >
            {part.text.trim()}
          </Text>
        ) : (
          <Markdown key={index} value={part.text} />
        );
      case "interaction":
        return <Interaction key={part.id} part={part} state={s} />;
      case "tool": {
        const command = part.input?.command;
        const shell = typeof command === "string" && command.length > 0;
        const path = part.input?.file_path ?? part.input?.path;
        const title = shell
          ? command
          : part.name + (typeof path === "string" ? " " + path : "");
        return (
          <Details
            key={index}
            title={title}
            shell={shell}
            failed={part.isError}
            detail={[
              shell ? command : JSON.stringify(part.input, null, 2),
              part.output,
            ]
              .filter(Boolean)
              .join("\n\n")}
          />
        );
      }
      case "thinking":
        return <Details key={index} title="Thinking" detail={part.text} />;
      case "collaboration":
        return (
          <Text
            key={index}
            className="font-sans text-sm leading-6"
            style={{ color: t.muted }}
          >
            {part.name || "Agent"} · {part.status}
          </Text>
        );
      case "turn-status":
        return null;
    }
  }
  return (
    <View className="gap-2">
      {live ? (
        <LiveRun
          startedAt={startedAt || block.t}
          parts={block.parts}
          open={expanded}
          toggle={steps.length ? () => expand(!expanded) : undefined}
        />
      ) : (
        !!steps.length && (
          <Pressable
            accessibilityRole="button"
            accessibilityState={{ expanded }}
            onPress={() => expand(!expanded)}
            className="flex-row flex-wrap justify-between items-center min-h-11 py-2 gap-x-2 rounded-md"
            style={{
              borderBottomWidth: 1,
              borderColor: expanded ? t.line : "transparent",
            }}
          >
            <View className="flex-row items-center gap-1.5">
              <Text
                className="font-sans text-[13px] leading-5"
                style={{ color: t.muted }}
              >
                {presentation.workedLabel(
                  startedAt || block.t,
                  block.endedAt,
                  steps.length,
                )}
              </Text>
              <RunChevron open={expanded} />
            </View>
            <View className="flex-row flex-wrap gap-x-3 items-center">
              {!!counts && (
                <Text className="font-sans text-xs" style={{ color: t.muted }}>
                  {counts}
                </Text>
              )}
              {!!block.endedAt && (
                <Text className="font-sans text-xs" style={{ color: t.muted }}>
                  {completionTime.format(block.endedAt)}
                </Text>
              )}
            </View>
          </Pressable>
        )
      )}
      {expanded &&
        steps.map((index, pos) => {
          const part = block.parts[index];
          return (
            <TurnEnter step key={"step-" + index}>
              <View
                style={{
                  position: "absolute",
                  left: 11,
                  top: -8,
                  bottom: pos === steps.length - 1 ? undefined : 0,
                  height: pos === steps.length - 1 ? 22 : undefined,
                  width: 1,
                  backgroundColor: t.line,
                }}
              />
              {part.kind === "tool" ? (
                <View
                  className="absolute left-0 items-center justify-center"
                  style={{
                    top: 2.5,
                    width: 23,
                    height: 23,
                    backgroundColor: t.canvas,
                  }}
                >
                  <Icon
                    name="CommandStep"
                    size={14}
                    color={part.isError ? t.error : t.muted}
                  />
                </View>
              ) : (
                <View
                  style={{
                    position: "absolute",
                    left: 4.5,
                    top: 7,
                    width: 13,
                    height: 13,
                    borderRadius: 7,
                    borderWidth: 3,
                    borderColor: t.canvas,
                    backgroundColor: t.faint,
                  }}
                />
              )}
              {renderPart(part, index, true)}
            </TurnEnter>
          );
        })}
      {reply.map((index) =>
        live && block.parts[index].kind === "text"
          ? null
          : renderPart(block.parts[index], index, false),
      )}
    </View>
  );
}
const mono = Platform.OS === "ios" ? "Menlo" : "monospace";
function Details({
  title,
  detail,
  shell,
  failed,
}: {
  title: string;
  detail: string;
  shell?: boolean;
  failed?: boolean;
}) {
  const t = useTheme();
  const [open, toggle] = useState(false);
  return (
    <View>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: open }}
        accessibilityLabel={title}
        onPress={() => toggle(!open)}
        hitSlop={4}
        className="flex-row items-center gap-2 min-h-7 rounded-md active:opacity-60"
      >
        {shell && (
          <Text style={{ fontFamily: mono, fontSize: 12, color: t.muted }}>
            $
          </Text>
        )}
        <Text
          numberOfLines={1}
          ellipsizeMode="tail"
          style={{
            flex: 1,
            minWidth: 0,
            fontFamily: mono,
            fontSize: 12,
            lineHeight: 20,
            color: failed ? t.error : t.text,
          }}
        >
          {title.replace(/\s+/g, " ")}
        </Text>
      </Pressable>
      {open && (
        <View
          className="rounded-lg border p-3 my-1"
          style={{ backgroundColor: t.surface, borderColor: t.line }}
        >
          <Text
            selectable
            style={{
              fontFamily: mono,
              fontSize: 12,
              lineHeight: 19,
              color: t.text,
            }}
          >
            {detail}
          </Text>
        </View>
      )}
    </View>
  );
}
export function Transcript({
  state: s,
  onReveal,
}: {
  state: WorkspaceState;
  onReveal: (query: string) => void;
}) {
  const t = useTheme();
  const wide = useWindowDimensions().width >= 768;
  const list = useRef<ScrollView>(null);
  const follow = useRef(true);
  const [jump, setJump] = useState(false);
  const [reveal, setReveal] = useState<{ time: number; revision: number }>();
  const { request, take } = useChatJumpRequest(s.active ?? "");
  useEffect(() => {
    if (!request || !s.ready || s.busy || !take(request)) return;
    onReveal(request.query);
    follow.current = false;
    void s.run(async () => {
      await s.showAround(request.hit.startSeq);
      setReveal((current) => ({
        time: request.hit.t,
        revision: (current?.revision ?? 0) + 1,
      }));
    });
  }, [request, take, s.ready, s.busy, s.run, s.showAround, onReveal]);
  const last = s.blocks[s.blocks.length - 1];
  const pending =
    s.running && !s.hasNewer && (last?.type !== "assistant" || last.isComplete);
  const blocks = s.blocks.map((block, index) => ({ block, index }));
  const target = reveal
    ? s.blocks.findLastIndex((block) => block.t <= reveal.time)
    : -1;
  return (
    <View className="flex-1">
      <MotionPreference>
        <ScrollView
          ref={list}
          keyboardShouldPersistTaps="handled"
          scrollEventThrottle={64}
          maintainVisibleContentPosition={{ minIndexForVisible: 0 }}
          onScroll={({ nativeEvent: e }) => {
            follow.current =
              e.contentSize.height -
                e.contentOffset.y -
                e.layoutMeasurement.height <
              80;
            setJump(!follow.current);
          }}
          onContentSizeChange={() => {
            if (follow.current && !s.hasNewer)
              list.current?.scrollToEnd({ animated: false });
          }}
          contentContainerStyle={{
            flexGrow: 1,
            justifyContent: blocks.length ? "flex-start" : "center",
            paddingHorizontal: 16,
            paddingVertical: 16,
            width: "100%",
            maxWidth: 800,
            alignSelf: "center",
            gap: wide ? 32 : 24,
          }}
        >
          {!!s.before && (
            <Action
              label="Load earlier messages"
              disabled={s.busy}
              onPress={() => s.run(s.older)}
            />
          )}
          {blocks.map(({ block: b, index: i }) => (
            <View
              key={`${b.type}-${b.t}-${i}-${i === target ? reveal?.revision : ""}`}
              onLayout={
                i === target
                  ? ({ nativeEvent }) => {
                      const y = nativeEvent.layout.y;
                      requestAnimationFrame(() =>
                        list.current?.scrollTo({
                          y: Math.max(0, y - 16),
                          animated: false,
                        }),
                      );
                    }
                  : undefined
              }
            >
              {i === target && (
                <View
                  key={reveal?.revision}
                  className="mb-1 h-0.5 rounded-full bg-accent-blue/60"
                />
              )}
              <Message
                startedAt={
                  s.blocks[i - 1]?.type === "user"
                    ? s.blocks[i - 1].t
                    : undefined
                }
                state={s}
                block={b}
              />
            </View>
          ))}
          {s.hasNewer && (
            <Action
              label="Load newer messages"
              disabled={s.busy}
              onPress={() => s.run(s.loadNewer)}
            />
          )}
          {pending && (
            <LiveRun startedAt={last?.type === "user" ? last.t : undefined} />
          )}
          {!pending &&
            !blocks.length &&
            (!s.loaded || (s.active && !s.ready) ? (
              <Text
                className="font-sans text-center text-sm"
                style={{ color: t.muted }}
              >
                {s.error ? "Unable to load conversation" : "Connecting…"}
              </Text>
            ) : (
              <View className="px-1 pb-5 items-center gap-2">
                <Text
                  className="text-[32px] leading-10 tracking-[-1.12px] text-center"
                  style={{
                    color: t.bright,
                    fontFamily:
                      Platform.OS === "web"
                        ? "Georgia, serif"
                        : Platform.OS === "ios"
                          ? "Georgia"
                          : "serif",
                  }}
                >
                  What’s on your mind?
                </Text>
                <Text
                  className="text-center font-sans text-sm leading-[22.75px] max-w-[464px]"
                  style={{ color: t.muted }}
                >
                  Your work can keep running on your server after you close this
                  tab.
                </Text>
              </View>
            ))}
        </ScrollView>
      </MotionPreference>
      {(jump || s.hasNewer) && (
        <View
          className="absolute bottom-1 self-center rounded-full border"
          style={{ backgroundColor: t.surface, borderColor: t.composerEdge }}
        >
          <Tool
            name="ArrowDown"
            label="Jump to latest"
            onPress={() =>
              void s.run(async () => {
                await s.returnToLatest();
                setReveal(undefined);
                follow.current = true;
                requestAnimationFrame(() => list.current?.scrollToEnd());
              })
            }
          />
        </View>
      )}
    </View>
  );
}
