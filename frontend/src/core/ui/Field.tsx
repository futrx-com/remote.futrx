import type { ComponentChildren } from "preact";

const VARIANTS = {
  /** Its own small card; long values are cut off. */
  card: {
    box: "rounded-md border border-line bg-tint px-3 py-2",
    label: "text-[11px] text-ink-400",
    value: "mt-0.5 truncate",
  },
  /** A cell in a divided grid; long values wrap. */
  cell: {
    box: "px-4 py-3 border-b border-line sm:border-r",
    label: "text-[10.5px] uppercase tracking-wide text-ink-400",
    value: "mt-1 break-words",
  },
} as const;

/** A label and its value. Render inside a <dl>, such as FieldGrid. */
export function Field({
  label,
  value,
  mono = false,
  tone,
  variant = "card",
}: {
  label: string;
  value: string;
  mono?: boolean;
  tone?: "warn";
  variant?: keyof typeof VARIANTS;
}) {
  const style = VARIANTS[variant];
  return (
    <div class={`min-w-0 ${style.box}`}>
      <dt class={style.label}>{label}</dt>
      <dd
        class={`text-[12.5px] ${style.value} ${mono ? "font-mono" : ""} ${
          tone === "warn" ? "text-accent-orange" : "text-ink-100"
        }`}
        title={value}
      >
        {value}
      </dd>
    </div>
  );
}

export function FieldGrid({ children }: { children: ComponentChildren }) {
  return <dl class="grid gap-2 sm:grid-cols-2">{children}</dl>;
}
