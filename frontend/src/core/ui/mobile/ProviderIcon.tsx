import { cssInterop } from "nativewind";
import { SvgXml } from "react-native-svg";
import { useInheritedTextClass } from "@/core/hooks/useInheritedTextClass.mobile";
import { colourLogoXml, monoLogoXml } from "@/core/ui/mobile/providerLogos.ts";
import { Ico } from "@/core/ui/mobile/Ico";
import { groupOf, mergeText, split } from "@/core/ui/mobile/Dom";

// An agent is recognised by its own mark. Colour logos keep their own fills;
// logos drawn in the text colour (currentColor) follow the theme. A China
// endpoint shows its vendor's mark, except GLM China, which is Zhipu's own
// platform rather than Z.ai's.
const COLOUR_ALIASES: Record<string, string> = {
  "glm-cn": "zhipu",
  "minimax-cn": "minimax",
};
const MONO_ALIASES: Record<string, string> = {
  codex: "openai",
  glm: "zai",
  "kimi-cn": "kimi",
};

// A paired harness, such as "withclaude-minimax", shows its vendor's mark.
const PAIRED_PREFIX = /^with(?:claude|codex)-/;

type Mark = { xml: string; mono: boolean };

function markFor(id: string): Mark | undefined {
  const find = (key: string): Mark | undefined => {
    const colour = colourLogoXml[COLOUR_ALIASES[key] ?? key];
    if (colour) return { xml: colour, mono: false };
    const mono = monoLogoXml[MONO_ALIASES[key] ?? key];
    return mono ? { xml: mono, mono: true } : undefined;
  };
  return find(id) ?? find(id.replace(PAIRED_PREFIX, ""));
}

function Drawn({
  xml,
  style,
}: {
  xml: string;
  style?: { color?: string; width?: number; height?: number };
}) {
  return (
    <SvgXml
      xml={xml}
      width={Number(style?.width ?? 14)}
      height={Number(style?.height ?? 14)}
      color={style?.color ?? "#888"}
    />
  );
}

const Styled = cssInterop(Drawn, { className: "style" });

export function ProviderIcon({
  provider: id,
  className = "h-3.5 w-3.5",
}: {
  provider: string;
  className?: string;
}) {
  const inherited = useInheritedTextClass();
  const mark = markFor(id);
  if (!mark) return <Ico name="Bot" className={`flex-none ${className}`} />;
  const { box, text } = split(className);
  const color = mergeText(inherited, text)
    .split(" ")
    .filter((token) => groupOf(token)?.endsWith("|color"))
    .join(" ");
  return <Styled xml={mark.xml} className={`flex-none ${box} ${color}`} />;
}
