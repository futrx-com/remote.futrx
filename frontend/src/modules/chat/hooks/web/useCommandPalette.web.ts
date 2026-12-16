import type { RefObject } from "preact";
import { foldCachedText } from "@/core/state/memory/web/textFoldCache.web.ts";
import {
  useCallback,
  useEffect,
  useMemo,
  useLayoutEffect,
  useRef,
  useState,
} from "preact/hooks";
import type { ChatProvider } from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/web/skill.web.ts";
import { commandPaletteState } from "@/modules/chat/services/web/commandPaletteState.web.ts";
import { useAvailableSkills } from "@/modules/chat/hooks/web/useAvailableSkills.web.ts";

export function useCommandPalette({
  provider,
  projectId,
  query,
  onSelect,
  onDismiss,
}: {
  provider: ChatProvider;
  projectId?: string;
  query: string;
  onSelect: (skill: RegisteredSkill) => void;
  onDismiss: () => void;
}) {
  const { skills, loading, error } = useAvailableSkills(provider, projectId);
  const [highlighted, setHighlighted] = useState(0);
  const items = useMemo(
    () => commandPaletteState.filter(skills, query, foldCachedText),
    [skills, query],
  );
  const itemsRef = useRef<RegisteredSkill[]>([]);
  itemsRef.current = items;

  useEffect(() => {
    setHighlighted(0);
  }, [items.length, query]);

  const highlight = useCallback((index: number) => {
    setHighlighted(index);
  }, []);

  const handleKeyDown = useCallback(
    (event: KeyboardEvent): boolean => {
      if (
        event.isComposing ||
        event.shiftKey ||
        event.ctrlKey ||
        event.metaKey ||
        event.altKey
      )
        return false;
      const currentItems = itemsRef.current;
      switch (
        commandPaletteState.actionForKey(event.key, currentItems.length)
      ) {
        case "dismiss":
          event.preventDefault();
          onDismiss();
          return true;
        case "next":
          event.preventDefault();
          setHighlighted((current) =>
            commandPaletteState.moveHighlight(current, 1, currentItems.length),
          );
          return true;
        case "previous":
          event.preventDefault();
          setHighlighted((current) =>
            commandPaletteState.moveHighlight(current, -1, currentItems.length),
          );
          return true;
        case "choose": {
          const selected = commandPaletteState.selectedItem(
            currentItems,
            highlighted,
          );
          if (!selected) return false;
          event.preventDefault();
          onSelect(selected);
          return true;
        }
        case "ignore":
          return false;
      }
    },
    [onSelect, highlighted, onDismiss],
  );

  return {
    items,
    registeredCount: skills.length,
    loading,
    error,
    highlighted,
    onHighlight: highlight,
    onChoose: onSelect,
    handleKeyDown,
  };
}

export function useCommandQuery(
  text: string,
  textareaRef: RefObject<HTMLTextAreaElement>,
  onTextChange: (value: string) => void,
  onSelectSkill: (skill: RegisteredSkill) => void,
) {
  const [caret, setCaret] = useState<number | null>(null);
  const pendingCaret = useRef<number | null>(null);
  const query = caret === null ? null : commandPaletteState.query(text, caret);

  useLayoutEffect(() => {
    const input = textareaRef.current;
    const position = pendingCaret.current;
    if (!input || position === null) return;
    pendingCaret.current = null;
    input.focus({ preventScroll: true });
    input.setSelectionRange(position, position);
  }, [text, caret]);

  function dismiss() {
    setCaret(null);
  }

  function edit(value: string) {
    const input = textareaRef.current;
    setCaret(
      input && input.selectionStart === input.selectionEnd
        ? input.selectionStart
        : null,
    );
    onTextChange(value);
  }

  function choose(skill: RegisteredSkill) {
    const input = textareaRef.current;
    if (
      !input ||
      caret === null ||
      input.value !== text ||
      input.selectionStart !== caret ||
      input.selectionEnd !== caret
    )
      return;
    const insertion = commandPaletteState.insert(text, caret, skill);
    if (!insertion) return;
    pendingCaret.current = insertion.caret;
    dismiss();
    onTextChange(insertion.text);
    onSelectSkill(skill);
  }

  return { query, edit, choose, dismiss };
}
