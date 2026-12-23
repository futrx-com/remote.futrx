import {
  LiveRun,
  TurnEnter,
  RunChevron,
  MotionPreference,
} from "@/modules/chat/ui/mobile/RunMotion";
import { useTurnInsights } from "@/modules/chat/hooks/useTurnInsights";
import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation";
import { useEffect, useMemo, useRef, useState } from "react";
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
import { Action, Icon, Row, useTheme } from "@/core/ui/mobile/Controls";
import { Markdown } from "@/modules/chat/ui/mobile/markdown/Markdown.tsx";
import { JumpToLatestButton } from "@/modules/chat/ui/mobile/messages/JumpToLatestButton.tsx";
import { useChatRewind } from "@/modules/chat/hooks/useChatRewind.ts";
import { MediaViewerOverlay } from "@/modules/chat/ui/mobile/files/MediaViewerOverlay.tsx";
import { StarterPrompts } from "@/modules/chat/ui/mobile/messages/StarterPrompts.tsx";
import { ThreadEmptyState } from "@/modules/chat/ui/mobile/messages/ThreadEmptyState.tsx";
import { THREAD_STARTER_SETS } from "@/modules/chat/constants/chat";
import { UserMessage } from "@/modules/chat/ui/mobile/messages/UserMessage.tsx";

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
  const rewindChat = useChatRewind();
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
      <View>
        <UserMessage
          text={block.text}
          t={block.t}
          userEmail={block.userEmail || s.session?.email}
          chatId={s.chat?.id}
          cwd={s.chat?.cwd}
          onRewind={(t, text) =>
            void rewindChat({
              ...s.rewindControls,
              rewindBeforeTimestamp: t,
              promptText: text,
              refreshMeta: async () => {},
              onComplete: () => {},
            })
          }
        />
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
          <Markdown key={index}>{part.text}</Markdown>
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
  const starters = useMemo(
    () =>
      THREAD_STARTER_SETS[
        Math.floor(Math.random() * THREAD_STARTER_SETS.length)
      ],
    [s.active],
  );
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
            paddingTop: 16,
            // Room between the last message and the composer, as on web.
            paddingBottom: 40,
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
            (s.error && (!s.loaded || (s.active && !s.ready)) ? (
              <Text
                className="font-sans text-center text-sm"
                style={{ color: t.muted }}
              >
                Unable to load conversation
              </Text>
            ) : (
              <View className="my-auto w-full flex-none">
                <ThreadEmptyState />
                {!s.draft && (
                  <StarterPrompts
                    starters={starters}
                    onPick={(prompt) => s.setDraft(prompt)}
                  />
                )}
              </View>
            ))}
        </ScrollView>
      </MotionPreference>
      {(jump || s.hasNewer) && (
        <JumpToLatestButton
          running={s.running}
          onClick={() =>
            void s.run(async () => {
              await s.returnToLatest();
              setReveal(undefined);
              follow.current = true;
              requestAnimationFrame(() => list.current?.scrollToEnd());
            })
          }
        />
      )}
      <MediaViewerOverlay />
    </View>
  );
}
