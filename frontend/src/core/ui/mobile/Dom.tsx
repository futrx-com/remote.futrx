// HTML-shaped primitives for React Native, so markup and Tailwind classes copy
// over from the web components unchanged. They cover the places where native
// layout differs from the DOM:
//   - `flex` means a row (native Views default to a column);
//   - text classes on a box reach the text and icons inside it;
//   - `grid place-items-center`, `space-y-*` and `truncate` have equivalents.
import { Children, type ReactNode, type Ref } from "react";
import {
  Pressable,
  Text,
  TextInput,
  View,
  type PressableProps,
  type StyleProp,
  type TextInputProps,
  type ViewProps,
  type ViewStyle,
} from "react-native";
import { cssInterop } from "nativewind";
import * as Icons from "@/core/ui/mobile/icons";
import {
  TextClassProvider,
  useInheritedTextClass,
} from "@/core/hooks/useInheritedTextClass.mobile";

// Later entries win within a group, so a child's colour replaces its parent's
// instead of depending on stylesheet order.
const groups: [string, RegExp][] = [
  ["size", /^text-(xs|sm|base|lg|xl|\dxl|\[[\d.]+(px|rem)\])$/],
  ["align", /^text-(left|center|right|start|end)$/],
  ["color", /^text-/],
  ["weight", /^font-/],
  ["leading", /^leading-/],
  ["tracking", /^tracking-/],
  ["case", /^(uppercase|lowercase|capitalize)$/],
  ["decoration", /^(underline|line-through)$/],
  ["numeric", /^tabular-nums$/],
];

function groupOf(token: string) {
  const parts = token.split(":");
  const name = parts.pop()!;
  const found = groups.find(([, pattern]) => pattern.test(name));
  return found && parts.join(":") + "|" + found[0];
}

export function mergeText(inherited: string, own: string) {
  const merged = new Map<string, string>();
  for (const token of `${inherited} ${own}`.split(/\s+/)) {
    const group = token && groupOf(token);
    if (group) merged.set(group, token);
  }
  return [...merged.values()].join(" ");
}

function split(className = "") {
  const box: string[] = [];
  const text: string[] = [];
  for (const token of className.split(/\s+/).filter(Boolean)) {
    if (token === "sidebar-nav-item" || token === "sidebar-section-label")
      box.push(token);
    else if (groupOf(token)) text.push(token);
    else if (token === "grid" || token === "place-items-center")
      box.push("items-center", "justify-center");
    else if (/^space-y-/.test(token)) box.push(token.replace("space-y", "gap"));
    else box.push(token);
  }
  const row = box.some((t) => t === "flex" || t === "inline-flex");
  if (row && !box.includes("flex-col")) box.unshift("flex-row");
  return { box: box.join(" "), text: text.join(" ") };
}

function wrap(children: ReactNode, className: string, lines?: number) {
  const items = Children.toArray(children);
  const textual = items.every(
    (item) => typeof item === "string" || typeof item === "number",
  );
  if (!items.length || !textual) return children;
  return (
    <Text numberOfLines={lines} className={className}>
      {children}
    </Text>
  );
}

type BoxProps = Omit<ViewProps, "children"> & {
  className?: string;
  children?: ReactNode;
  ref?: Ref<View>;
};

export function Div({ className, children, ...props }: BoxProps) {
  const inherited = useInheritedTextClass();
  const { box, text } = split(className);
  const next = mergeText(inherited, text);
  return (
    <TextClassProvider value={next}>
      <View {...props} className={box}>
        {wrap(children, next)}
      </View>
    </TextClassProvider>
  );
}

export function Span({ className = "", children, ...props }: BoxProps) {
  const inherited = useInheritedTextClass();
  if (/(^|\s)sr-only(\s|$)/.test(className)) return null;
  const items = Children.toArray(children);
  const textual =
    items.length > 0 &&
    items.every((i) => typeof i === "string" || typeof i === "number");
  const boxed = /(^|\s)(flex|inline-flex|grid)(\s|$)/.test(className);
  if (!textual || boxed)
    return (
      <Div {...props} className={className}>
        {children}
      </Div>
    );
  const truncate = /(^|\s)truncate(\s|$)/.test(className);
  const { box, text } = split(className);
  return (
    <Text
      numberOfLines={truncate ? 1 : undefined}
      className={`${mergeText(inherited, text)} ${box}`}
    >
      {children}
    </Text>
  );
}

export function Button({
  className,
  children,
  onClick,
  disabled,
  label,
  style,
  ref,
  ...props
}: Omit<PressableProps, "children" | "onPress" | "style"> & {
  className?: string;
  children?: ReactNode;
  onClick?: PressableProps["onPress"];
  label?: string;
  style?: StyleProp<ViewStyle>;
  ref?: Ref<View>;
}) {
  const inherited = useInheritedTextClass();
  const { box, text } = split(className);
  const next = mergeText(inherited, text);
  return (
    <TextClassProvider value={next}>
      <Pressable
        {...props}
        ref={ref}
        accessibilityRole={props.accessibilityRole ?? "button"}
        accessibilityLabel={label}
        disabled={disabled}
        onPress={onClick}
        style={style}
        className={`${box} active:opacity-70 ${disabled ? "opacity-40" : ""}`}
      >
        {wrap(children, next, 1)}
      </Pressable>
    </TextClassProvider>
  );
}

export function Input({
  className,
  ref,
  ...props
}: TextInputProps & { className?: string; ref?: Ref<TextInput> }) {
  const inherited = useInheritedTextClass();
  const { box, text } = split(className);
  return (
    <TextInput
      ref={ref}
      placeholderTextColor="#8a909c"
      {...props}
      className={`${mergeText(inherited, text)} ${box}`}
      style={[{ minWidth: 0, padding: 0 }, props.style]}
    />
  );
}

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
