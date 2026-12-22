import { useEffect, useRef, useState } from "react";
import {
  Animated,
  Easing,
  Platform,
  Text,
  View,
  useWindowDimensions,
} from "react-native";
import Svg, { Defs, LinearGradient, Rect, Stop } from "react-native-svg";
import type { TextInput } from "react-native";
import { Pressable } from "react-native";
import { Icon, useTheme } from "@/core/ui/mobile/Controls";
import { ProviderIcon } from "@/core/ui/mobile/ProviderIcon";
import { ExtensionSlot } from "@/modules/applications/ui/mobile/ExtensionSlot";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions";
import { useReducedMotion } from "@/modules/chat/hooks/useReducedMotion";
import { useMobileUpload } from "@/modules/chat/hooks/useMobileUpload";
import { useSkillCommands } from "@/modules/chat/hooks/useSkillCommands";
import type { RegisteredSkill } from "@/modules/chat/models/skill";
import { AttachButton } from "@/modules/chat/ui/mobile/composer/AttachButton";
import { AttachmentTray } from "@/modules/chat/ui/mobile/composer/AttachmentTray";
import { BackgroundTasks } from "@/modules/chat/ui/mobile/composer/BackgroundTasks";
import { CommandPalette } from "@/modules/chat/ui/mobile/composer/CommandPalette";
import { ComposerAgentControls } from "@/modules/chat/ui/mobile/composer/ComposerAgentControls";
import { ComposerDropOverlay } from "@/modules/chat/ui/mobile/composer/ComposerDropOverlay";
import { ComposerExecutionControls } from "@/modules/chat/ui/mobile/composer/ComposerExecutionControls";
import { PromptTextarea } from "@/modules/chat/ui/mobile/composer/PromptTextarea";
import { QueuedPromptList } from "@/modules/chat/ui/mobile/composer/QueuedPromptList";
import { SelectedSkillChips } from "@/modules/chat/ui/mobile/composer/SelectedSkillChips";
import { SendControls } from "@/modules/chat/ui/mobile/composer/SendControls";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";

const AnimatedGradient = Animated.createAnimatedComponent(LinearGradient);

// The web composer's working signal (`.codex-composer-card[data-working]::after`
// in styles/chat.css): a 110deg gradient, 260% of the card wide, swept across a
// 1px ring on the card's edge from background-position 120% to -100% every 3.2s.
const SWEEP_SCALE = 2.6;
const SIN = Math.sin((110 * Math.PI) / 180);
const COS = Math.abs(Math.cos((110 * Math.PI) / 180));

/** While the agent works, a light sweeps along the composer's edge, as on web. */
function WorkingEdge({ width, height }: { width: number; height: number }) {
  const t = useTheme();
  const reduced = useReducedMotion();
  const progress = useRef(new Animated.Value(0)).current;
  useEffect(() => {
    if (reduced) return;
    const loop = Animated.loop(
      Animated.timing(progress, {
        toValue: 1,
        duration: 3200,
        easing: Easing.linear,
        useNativeDriver: false,
        isInteraction: false,
      }),
    );
    loop.start();
    return () => loop.stop();
  }, [reduced, progress]);
  if (reduced || !width || !height) return null;
  const image = width * SWEEP_SCALE;
  // Half the gradient line, as CSS measures it for this angle and box.
  const half = (image * SIN + height * COS) / 2;
  const dx = SIN * half;
  const dy = COS * half;
  // The gradient image's centre travels with its background-position:
  // offset = (width - image) * position, from 120% to -100%.
  const centre = (position: number) => (width - image) * position + image / 2;
  const from = centre(1.2);
  const to = centre(-1);
  const x = (sign: number) =>
    progress.interpolate({
      inputRange: [0, 1],
      outputRange: [from + sign * dx, to + sign * dx],
    });
  return (
    <Svg
      pointerEvents="none"
      width={width}
      height={height}
      style={{ position: "absolute", top: -1, left: -1 }}
      accessible={false}
    >
      <Defs>
        <AnimatedGradient
          id="working-edge"
          gradientUnits="userSpaceOnUse"
          x1={x(-1)}
          x2={x(1)}
          y1={height / 2 - dy}
          y2={height / 2 + dy}
        >
          <Stop offset="0.25" stopColor={t.signalFrom} stopOpacity="0" />
          <Stop offset="0.42" stopColor={t.signalFrom} stopOpacity="1" />
          <Stop offset="0.52" stopColor={t.signalTo} stopOpacity="1" />
          <Stop offset="0.7" stopColor={t.signalTo} stopOpacity="0" />
        </AnimatedGradient>
      </Defs>
      <Rect
        x={0.5}
        y={0.5}
        width={width - 1}
        height={height - 1}
        rx={21.5}
        fill="none"
        stroke="url(#working-edge)"
        strokeWidth={1}
      />
    </Svg>
  );
}

export function ChatComposer({ state: s }: { state: WorkspaceState }) {
  const t = useTheme();
  const { upload, uploadDropped } = useMobileUpload();
  const commands = useSkillCommands();
  const { width } = useWindowDimensions();
  const desktop = width >= 768;
  const [expanded, setExpanded] = useState(false);
  const [focus, setFocus] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [size, setSize] = useState({ width: 0, height: 0 });
  const [caret, setCaret] = useState(-1);
  const [dismissed, setDismissed] = useState<string | null>(null);
  const inputRef = useRef<TextInput>(null);
  const cardRef = useRef<View>(null);

  const message = s.attached.message;
  const query =
    s.skillsEnabled && caret >= 0 && dismissed !== message
      ? commands.query(message, caret)
      : null;
  const disabled =
    s.busy || !s.loaded || (!!s.active && !s.ready) || !s.draft.trim();

  // Files can be dropped onto the composer where the platform has a DOM.
  useEffect(() => {
    if (Platform.OS !== "web") return;
    const card = cardRef.current as unknown as HTMLElement | null;
    if (!card?.addEventListener) return;
    let depth = 0;
    const hasFiles = (event: DragEvent) =>
      !!event.dataTransfer?.types.includes("Files");
    const enter = (event: DragEvent) => {
      if (!hasFiles(event)) return;
      event.preventDefault();
      depth += 1;
      setDragging(true);
    };
    const over = (event: DragEvent) => {
      if (hasFiles(event)) event.preventDefault();
    };
    const leave = () => {
      depth = Math.max(0, depth - 1);
      if (!depth) setDragging(false);
    };
    const drop = (event: DragEvent) => {
      if (!hasFiles(event)) return;
      event.preventDefault();
      depth = 0;
      setDragging(false);
      const files = Array.from(event.dataTransfer?.files ?? []);
      if (files.length) void s.run(() => uploadDropped(s, files));
    };
    card.addEventListener("dragenter", enter);
    card.addEventListener("dragover", over);
    card.addEventListener("dragleave", leave);
    card.addEventListener("drop", drop);
    return () => {
      card.removeEventListener("dragenter", enter);
      card.removeEventListener("dragover", over);
      card.removeEventListener("dragleave", leave);
      card.removeEventListener("drop", drop);
    };
  }, [s.run, s.chat, s.origin]);

  function chooseSkill(skill: RegisteredSkill) {
    const insertion = commands.insert(message, caret, skill);
    if (!insertion) return;
    s.setMessage(insertion.text);
    setCaret(insertion.caret);
    setDismissed(insertion.text);
    const selected = commands.select(skill, s.provider);
    if (!commands.isSelected(s.selectedSkills, skill, s.provider))
      void s.run(() => s.setSelectedSkills([...s.selectedSkills, selected]));
  }

  const controls = (
    <View
      className="flex-row flex-wrap items-center gap-x-1.5 gap-y-1"
      style={{ flexShrink: 1, flexGrow: 1, flexBasis: 0 }}
    >
      <ComposerAgentControls state={s} />
      <ComposerExecutionControls state={s} />
    </View>
  );
  return (
    <View>
      <BackgroundTasks tasks={s.backgroundTasks} chatId={s.active} />
      {query !== null && (
        <CommandPalette
          provider={s.provider}
          projectId={s.projectId}
          query={query}
          onSelect={chooseSkill}
        />
      )}
      <View
        ref={cardRef}
        onLayout={(event) => setSize(event.nativeEvent.layout)}
        className={`mx-3 ${desktop ? "mb-1.5" : "mb-3"} rounded-[22px] border px-3 pt-2.5 pb-2`}
        style={{
          backgroundColor: t.composer,
          borderColor: focus ? t.accentBorder : t.composerEdge,
          boxShadow: focus
            ? [
                {
                  offsetX: 0,
                  offsetY: 0,
                  blurRadius: 0,
                  spreadDistance: 3,
                  color: t.accentRing,
                },
                ...t.shadow,
              ]
            : t.shadow,
        }}
      >
        {s.running && <WorkingEdge width={size.width} height={size.height} />}
        {dragging && <ComposerDropOverlay />}
        <SelectedSkillChips
          skills={s.selectedSkills}
          disabled={s.busy || s.running}
          onRemove={(skill) =>
            void s.run(() =>
              s.setSelectedSkills(
                commands.without(s.selectedSkills, skill, s.provider),
              ),
            )
          }
        />
        <QueuedPromptList
          queuedPrompts={s.queuedPrompts}
          onRemove={s.removeQueuedPrompt}
        />
        <AttachmentTray
          paths={s.attached.paths}
          chatId={s.chat?.id}
          onRemove={s.removeAttachment}
        />
        <PromptTextarea
          value={message}
          running={s.running}
          inputRef={inputRef}
          onChangeText={(text) => {
            setCaret(text.length);
            setDismissed(null);
            s.setMessage(text);
          }}
          onSelectionChange={setCaret}
          onFocusChange={setFocus}
        />
        <View className="flex-row items-center gap-1.5 pt-1.5">
          <ExtensionSlot
            name={EXTENSION_SLOTS.composerActions}
            projectId={s.projectId}
          />
          {desktop ? (
            controls
          ) : (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Composer settings"
              accessibilityState={{ expanded }}
              className="flex-row items-center flex-1 h-8 gap-1.5 px-2"
              onPress={() => setExpanded(!expanded)}
            >
              <ProviderIcon
                provider={s.provider}
                className="h-3.5 w-3.5 text-ink-300"
              />
              <Text
                numberOfLines={1}
                className="font-medium shrink"
                style={{ color: t.muted, fontSize: 12.5 }}
              >
                {s.summary}
              </Text>
              <Icon name="ChevronDown" size={12} />
            </Pressable>
          )}
          <AttachButton
            disabled={s.busy || !s.loaded}
            onPress={() => void s.run(() => upload(s))}
          />
          <SendControls
            running={s.running}
            hasContent={!!s.draft.trim()}
            disabled={disabled}
            onSend={() => void s.run(s.send)}
            onStop={s.stop}
          />
        </View>
        {!desktop && expanded && (
          <View
            className="flex-row border-t pt-2 mt-2"
            style={{ borderColor: t.line }}
          >
            {controls}
          </View>
        )}
      </View>
    </View>
  );
}
