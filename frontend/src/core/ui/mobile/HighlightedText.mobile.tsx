import { Text } from "react-native";
import type { MatchSpan } from "@/core/models/textMatch";

export function HighlightedText({
  text,
  spans,
  lines,
  className,
}: {
  text: string;
  spans: readonly MatchSpan[];
  lines: number;
  className: string;
}) {
  let cursor = 0;
  const parts = spans.map((span) => {
    const start = Math.max(cursor, Math.min(span.start, text.length));
    const end = Math.max(start, Math.min(span.end, text.length));
    const before = text.slice(cursor, start);
    cursor = end;
    return (
      <Text key={span.start}>
        {before}
        <Text className="bg-accent-blue/25 text-accent-blue">
          {text.slice(start, end)}
        </Text>
      </Text>
    );
  });
  return (
    <Text numberOfLines={lines} className={className}>
      {parts}
      {text.slice(cursor)}
    </Text>
  );
}
