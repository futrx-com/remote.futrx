import type { ComponentChildren, JSX } from "preact";

const SIZES = {
  md: "h-7 w-7 rounded",
  lg: "h-9 w-9 rounded-md",
} as const;

const TONES = {
  ghost: "text-ink-300 hover:bg-tint-strong hover:text-ink-50",
  danger: "text-ink-300 hover:bg-tint-strong hover:text-accent-red",
  framed: "border border-line bg-tint text-ink-200 hover:bg-tint-strong",
} as const;

export type IconButtonProps = Omit<
  JSX.IntrinsicElements["button"],
  "class" | "size" | "type" | "aria-label" | "children"
> & {
  /** Accessible name, since the button shows only an icon. */
  label: string;
  size?: keyof typeof SIZES;
  tone?: keyof typeof TONES;
  /** Placement only (margins, order, visibility). */
  class?: string;
};

/** A square, icon-only button. */
export function IconButton({
  label,
  size = "md",
  tone = "ghost",
  class: className = "",
  children,
  ...rest
}: IconButtonProps & { children: ComponentChildren }) {
  return (
    <button
      {...rest}
      type="button"
      aria-label={label}
      class={`grid flex-none place-items-center transition-colors disabled:opacity-50 ${SIZES[size]} ${TONES[tone]} ${className}`}
    >
      {children}
    </button>
  );
}
