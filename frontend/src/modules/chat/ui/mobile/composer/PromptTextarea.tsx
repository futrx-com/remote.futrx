import { useLayoutEffect, useState, type Ref } from "react";
import {
  Platform,
  TextInput,
  useWindowDimensions,
  type NativeSyntheticEvent,
  type TextInputSelectionChangeEventData,
} from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

export function PromptTextarea({
  value,
  running,
  inputRef,
  onChangeText,
  onSelectionChange,
  onFocusChange,
}: {
  value: string;
  running: boolean;
  inputRef: Ref<TextInput> & { current?: TextInput | null };
  onChangeText: (text: string) => void;
  onSelectionChange: (caret: number) => void;
  onFocusChange: (focused: boolean) => void;
}) {
  const t = useTheme();
  const { width } = useWindowDimensions();
  const [height, setHeight] = useState(48);
  useLayoutEffect(() => {
    if (Platform.OS !== "web" || !inputRef.current) return;
    const field = inputRef.current as unknown as HTMLTextAreaElement;
    field.style.height = "auto";
    field.style.height = Math.min(220, Math.max(48, field.scrollHeight)) + "px";
  }, [value, width]);
  return (
    <TextInput
      multiline
      numberOfLines={1}
      ref={inputRef}
      onContentSizeChange={
        Platform.OS === "web"
          ? undefined
          : (event) => setHeight(event.nativeEvent.contentSize.height)
      }
      onSelectionChange={(
        event: NativeSyntheticEvent<TextInputSelectionChangeEventData>,
      ) => {
        const { start, end } = event.nativeEvent.selection;
        onSelectionChange(start === end ? start : -1);
      }}
      accessibilityLabel="Chat message"
      placeholder={
        running ? "Queue a follow-up" : "Describe what you want to do"
      }
      placeholderTextColor={t.subtle}
      value={value}
      onChangeText={onChangeText}
      onFocus={() => onFocusChange(true)}
      onBlur={() => onFocusChange(false)}
      className="font-sans p-1.5 outline-none"
      style={{
        color: t.text,
        textAlignVertical: "top",
        fontSize: width >= 768 ? 15 : 16,
        lineHeight: 25,
        height: Math.min(220, Math.max(48, value ? height : 48)),
        ...Platform.select({ web: { outlineWidth: 0 } }),
      }}
    />
  );
}
