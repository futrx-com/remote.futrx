// HTML-shaped primitives for React Native, so markup and Tailwind classes copy
// over from the web components unchanged. They cover the places where native
// layout differs from the DOM:
//   - `flex` means a row (native Views default to a column);
//   - text classes on a box reach the text and icons inside it;
//   - `grid place-items-center`, `space-y-*` and `truncate` have equivalents.
import {
  Children,
  Fragment,
  isValidElement,
  type ReactNode,
  type Ref,
} from "react";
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
import {
  InsideTextProvider,
  TextClassProvider,
  useInsideText,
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
  ["style", /^(italic|not-italic)$/],
  ["numeric", /^tabular-nums$/],
];

export function groupOf(token: string) {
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

export function split(className = "") {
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
  if (!Children.toArray(children).length || !inline(children)) return children;
  return (
    <Text numberOfLines={lines} className={className}>
      {children}
    </Text>
  );
}

type BoxProps = Omit<ViewProps, "children"> & {
  /** The web `aria-label`. */
  label?: string;
  className?: string;
  children?: ReactNode;
  ref?: Ref<View>;
};

export function Div({ className, children, label, ...props }: BoxProps) {
  const inherited = useInheritedTextClass();
  const { box, text } = split(className);
  const next = mergeText(inherited, text);
  return (
    <TextClassProvider value={next}>
      <View {...props} accessibilityLabel={label} className={box}>
        {wrap(children, next)}
      </View>
    </TextClassProvider>
  );
}

function inline(children: ReactNode): boolean {
  return Children.toArray(children).every(
    (item) =>
      typeof item === "string" ||
      typeof item === "number" ||
      (isValidElement(item) &&
        (item.type === Span ||
          (item.type === Fragment &&
            inline((item.props as { children?: ReactNode }).children)))),
  );
}

export function Span({
  className = "",
  children,
  onClick,
  label,
  ...props
}: BoxProps & { onClick?: () => void }) {
  const inherited = useInheritedTextClass();
  const nested = useInsideText();
  if (/(^|\s)sr-only(\s|$)/.test(className)) return null;
  const hasChildren = Children.toArray(children).length > 0;
  const boxed = /(^|\s)(flex|inline-flex|grid)(\s|$)/.test(className);
  if (!hasChildren || !inline(children) || (boxed && !nested))
    return (
      <Div {...props} label={label} className={className}>
        {children}
      </Div>
    );
  const truncate = /(^|\s)truncate(\s|$)/.test(className);
  const { box, text } = split(className);
  const background = box
    .split(" ")
    .filter((token) => /^bg-/.test(token))
    .join(" ");
  return (
    <InsideTextProvider value>
      <Text
        numberOfLines={truncate ? 1 : undefined}
        onPress={onClick}
        accessibilityLabel={label}
        className={`${mergeText(inherited, text)} ${nested ? background : box}`}
      >
        {children}
      </Text>
    </InsideTextProvider>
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
