import type { ReactNode } from "react";
import { Button } from "@/core/ui/mobile/Dom";

const SIZES = {
  md: "h-7 w-7 rounded",
  lg: "h-9 w-9 rounded-md",
} as const;

const TONES = {
  ghost: "text-ink-300",
  danger: "text-ink-300",
  framed: "border border-line bg-tint text-ink-200",
} as const;

export type IconButtonProps = {
  /** Accessible name, since the button shows only an icon. */
  label: string;
  title?: string;
  size?: keyof typeof SIZES;
  tone?: keyof typeof TONES;
  disabled?: boolean;
  onClick?: () => void;
  /** Placement only (margins, order, visibility). */
  className?: string;
  accessibilityState?: { expanded?: boolean };
};

/** A square, icon-only button. */
export function IconButton({
  label,
  size = "md",
  tone = "ghost",
  className = "",
  children,
  onClick,
  disabled,
  accessibilityState,
}: IconButtonProps & { children: ReactNode }) {
  return (
    <Button
      label={label}
      onClick={onClick}
      disabled={disabled}
      accessibilityState={accessibilityState}
      className={`grid flex-none place-items-center ${SIZES[size]} ${TONES[tone]} ${className}`}
    >
      {children}
    </Button>
  );
}
