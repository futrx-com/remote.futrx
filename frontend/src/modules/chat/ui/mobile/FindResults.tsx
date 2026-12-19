import { useState } from "react";
import { ScrollView } from "react-native";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { ConversationSearchHit } from "@/core/models/conversationSearch";
import { useNativeChatFind } from "@/modules/chat/hooks/useNativeChatFind";
import { MessageHitRow } from "@/core/ui/mobile/MessageHitRow";

const stepClass =
  "grid h-8 w-8 md:h-6 md:w-6 place-items-center rounded text-ink-300 hover:bg-tint-strong";

export function FindResults({
  chatId,
  query,
  listOpen,
  focus,
  onChange,
  onShowResults,
  onClose,
  onSelect,
}: {
  chatId: string;
  query: string;
  listOpen: boolean;
  focus: boolean;
  onChange: (text: string) => void;
  onShowResults: () => void;
  onClose: () => void;
  onSelect: (hit: ConversationSearchHit) => void;
}) {
  const find = useNativeChatFind(chatId, query, true);
  const [selected, setSelected] = useState<{ query: string; id: string }>();
  const index =
    selected?.query === query
      ? find.hits.findIndex(({ itemId }) => itemId === selected.id)
      : -1;
  const total = find.hits.length;
  const count = `${total}${find.hasMore ? "+" : ""}`;
  const status = !query.trim()
    ? ""
    : find.loading
      ? "Searching…"
      : find.error && !total
        ? "Search failed"
        : !total
          ? "No results"
          : index >= 0
            ? `${index + 1} of ${count}`
            : `${count} ${total === 1 && !find.hasMore ? "result" : "results"}`;

  function select(hit: ConversationSearchHit) {
    setSelected({ query, id: hit.itemId });
    onSelect(hit);
  }

  function step(direction: 1 | -1) {
    if (!total) return;
    if (direction === 1 && index === total - 1 && find.hasMore) {
      void find.loadMore().then((hit) => {
        if (hit) select(hit);
      });
      return;
    }
    const next =
      index < 0 && direction < 0
        ? total - 1
        : (index + direction + total) % total;
    select(find.hits[next]);
  }

  return (
    <Div
      className="absolute right-3 top-3 z-30 w-[94%] max-w-[544px] gap-1 rounded-card border border-line bg-raised px-2 py-1.5 shadow-pop"
      accessibilityLabel="Find in chat"
    >
      <Div className="flex items-center gap-1.5">
        <Ico name="Search" className="h-3.5 w-3.5 text-ink-400" />
        <Input
          autoFocus={focus}
          selectTextOnFocus
          value={query}
          onChangeText={(text) => {
            setSelected(undefined);
            onChange(text);
          }}
          onSubmitEditing={() => step(1)}
          returnKeyType="search"
          maxLength={512}
          autoCorrect={false}
          autoCapitalize="none"
          spellCheck={false}
          placeholder="Find in chat"
          accessibilityLabel="Find in chat"
          className="min-w-0 flex-1 text-[12.5px] text-ink-100"
        />
        {!!status && (
          <Div
            accessibilityLiveRegion="polite"
            className={`tabular-nums text-[11px] ${status === "No results" ? "text-accent-red" : "text-ink-400"}`}
          >
            {status}
          </Div>
        )}
        <Button
          label="Previous match"
          disabled={!total}
          onClick={() => step(-1)}
          className={stepClass}
        >
          <Ico name="ArrowUp" className="h-3.5 w-3.5" />
        </Button>
        <Button
          label="Next match"
          disabled={!total || find.loadingMore}
          onClick={() => step(1)}
          className={stepClass}
        >
          <Ico name="ArrowDown" className="h-3.5 w-3.5" />
        </Button>
        <Button label="Close find" onClick={onClose} className={stepClass}>
          <Ico name="X" className="h-3.5 w-3.5" />
        </Button>
      </Div>
      {find.error && (
        <Div accessibilityRole="alert" className="px-1 text-xs text-accent-red">
          {find.error}
        </Div>
      )}
      {total > 0 &&
        (listOpen ? (
          <ScrollView
            className="mt-1.5 border-t border-line pt-1.5"
            style={{ maxHeight: 320 }}
            keyboardShouldPersistTaps="handled"
          >
            {find.hits.map((hit) => (
              <MessageHitRow
                key={hit.itemId}
                hit={hit}
                selected={hit.itemId === find.hits[index]?.itemId}
                onSelect={() => select(hit)}
              />
            ))}
            {find.hasMore && (
              <Button
                onClick={() => void find.loadMore()}
                disabled={find.loadingMore}
                className="self-center px-2.5 py-2 text-[11px] text-ink-400"
              >
                {find.loadingMore ? "Loading more…" : "Load more messages"}
              </Button>
            )}
          </ScrollView>
        ) : (
          <Button
            onClick={onShowResults}
            className="self-start rounded px-1 text-[11px] text-ink-400"
          >
            Show all results
          </Button>
        ))}
    </Div>
  );
}
