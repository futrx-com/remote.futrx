import { View } from "react-native";
import { Children, Fragment, isValidElement, type ReactNode } from "react";
import { Div, Span } from "@/core/ui/mobile/Dom";

const VARIANTS = {
  /** Its own small card; long values are cut off. */
  card: {
    box: "rounded-md border border-line bg-tint px-3 py-2",
    label: "text-[11px] text-ink-400",
    value: "mt-0.5",
  },
  /** A cell in a divided grid; long values wrap. */
  cell: {
    box: "w-full border-b border-line px-4 py-3 sm:w-1/2",
    label: "text-[10.5px] uppercase tracking-wide text-ink-400",
    value: "mt-1",
  },
} as const;

/** A label and its value. */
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
    <View className={`min-w-0 ${style.box}`}>
      <Span className={style.label}>{label}</Span>
      <Span
        className={`text-[12.5px] ${style.value} ${mono ? "font-mono" : ""} ${
          tone === "warn" ? "text-accent-orange" : "text-ink-100"
        }`}
      >
        {value}
      </Span>
    </View>
  );
}

function cells(children: ReactNode): ReactNode[] {
  return Children.toArray(children).flatMap((child) =>
    isValidElement<{ children?: ReactNode }>(child) && child.type === Fragment
      ? cells(child.props.children)
      : [child],
  );
}

/** Fields two to a row, as the web grid lays them out. */
export function FieldGrid({ children }: { children: ReactNode }) {
  return (
    <Div className="flex flex-row flex-wrap gap-2">
      {cells(children).map((child, index) => (
        <Div key={index} className="min-w-[140px] flex-grow basis-0">
          {child}
        </Div>
      ))}
    </Div>
  );
}
