const VARIANTS = {
  card: "rounded-card border border-line bg-surface text-sm text-ink-300",
  dashed:
    "rounded-md border border-dashed border-white/10 text-center text-[12.5px] text-ink-400",
  plain: "text-[12.5px] text-ink-400",
} as const;

const PADDING = {
  card: "px-4 py-5",
  dashed: "px-3 py-4",
  plain: "px-4 py-5",
} as const;

/** The "nothing here" message. */
export function EmptyState({
  text,
  variant = "card",
  compact = false,
}: {
  text: string;
  variant?: keyof typeof VARIANTS;
  compact?: boolean;
}) {
  return (
    <div
      className={`${VARIANTS[variant]} ${compact ? "px-3 py-2.5" : PADDING[variant]}`}
    >
      {text}
    </div>
  );
}
