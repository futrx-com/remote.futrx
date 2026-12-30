import type { IconType } from "#core/ui/icons.ts";

// Use the same tone for a subject across screens.
export type Tone = "primary" | "sapphire" | "teal" | "violet" | "amber" | "rose" | "emerald";
const pixels = { row: 21, heading: 19, tile: 17, empty: 30 };

export function Badge({ icon: Icon, tone = "primary", size = "row" }: { icon: IconType; tone?: Tone; size?: keyof typeof pixels }) {
  return (
    <span className={"badge badge-" + size} data-tone={tone} aria-hidden="true">
      <Icon size={pixels[size]} />
    </span>
  );
}
