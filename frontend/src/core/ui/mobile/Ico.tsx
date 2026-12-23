import type { JSX } from "react";
import { cssInterop } from "nativewind";
import * as Icons from "@/core/ui/mobile/icons";
import { groupOf, mergeText, split } from "@/core/ui/mobile/Dom";
import { useInheritedTextClass } from "@/core/hooks/useInheritedTextClass.mobile";

function Drawn({
  name,
  style,
}: {
  name: keyof typeof Icons;
  style?: { color?: string; width?: number; height?: number };
}) {
  const Glyph = Icons[name];
  return (
    <Glyph
      size={Number(style?.width ?? style?.height ?? 16)}
      color={style?.color ?? "#888"}
    />
  );
}

const Styled = cssInterop(Drawn, { className: "style" });

/** A web icon: size and colour come from classes, as with `currentColor`. */
export function Ico({
  name,
  className = "",
}: {
  name: keyof typeof Icons;
  className?: string;
}) {
  const inherited = useInheritedTextClass();
  const { box, text } = split(className);
  const color = mergeText(inherited, text)
    .split(" ")
    .filter((token) => groupOf(token)?.endsWith("|color"))
    .join(" ");
  return <Styled name={name} className={`${box} ${color}`} />;
}

export type IconComponent = (props: {
  size: number;
  color: string;
}) => JSX.Element;

function DrawnComponent({
  as: Glyph,
  style,
}: {
  as: IconComponent;
  style?: { color?: string; width?: number; height?: number };
}) {
  return (
    <Glyph
      size={Number(style?.width ?? style?.height ?? 16)}
      color={style?.color ?? "#888"}
    />
  );
}

const StyledComponent = cssInterop(DrawnComponent, { className: "style" });

/** An icon passed around as a value, the way web passes `Icon={Server}`. */
export function IcoOf({
  as,
  className = "",
}: {
  as: IconComponent;
  className?: string;
}) {
  const inherited = useInheritedTextClass();
  const { box, text } = split(className);
  const color = mergeText(inherited, text)
    .split(" ")
    .filter((token) => groupOf(token)?.endsWith("|color"))
    .join(" ");
  return <StyledComponent as={as} className={`${box} ${color}`} />;
}
