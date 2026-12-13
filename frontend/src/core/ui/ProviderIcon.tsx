import { Bot } from "@/core/ui/icons.tsx";
import antigravity from "@/core/ui/providers/antigravity.svg";
import claude from "@/core/ui/providers/claude.svg";
import deepseek from "@/core/ui/providers/deepseek.svg";
import fireworks from "@/core/ui/providers/fireworks.svg";
import huggingface from "@/core/ui/providers/huggingface.svg";
import minimax from "@/core/ui/providers/minimax.svg";
import novita from "@/core/ui/providers/novita.svg";
import siliconflow from "@/core/ui/providers/siliconflow.svg";
import stepfun from "@/core/ui/providers/stepfun.svg";
import together from "@/core/ui/providers/together.svg";
import zhipu from "@/core/ui/providers/zhipu.svg";
import anthropic from "./providers/anthropic.svg?raw";
import deepinfra from "./providers/deepinfra.svg?raw";
import kimi from "./providers/kimi.svg?raw";
import longcat from "./providers/longcat.svg?raw";
import mimo from "./providers/mimo.svg?raw";
import ollama from "./providers/ollama.svg?raw";
import openai from "./providers/openai.svg?raw";
import openrouter from "./providers/openrouter.svg?raw";
import vercel from "./providers/vercel.svg?raw";
import xai from "./providers/xai.svg?raw";
import zai from "./providers/zai.svg?raw";

// An agent is recognised by its own mark. Colour logos load as images, which
// keeps the ids inside them out of the page; logos drawn in the text colour
// (currentColor) are inlined so they follow the theme. These are bundled
// files, never input. A China endpoint shows its vendor's mark, except GLM
// China, which is Zhipu's own platform rather than Z.ai's.
const colourLogos: Record<string, string> = {
  antigravity,
  claude,
  deepseek,
  fireworks,
  "glm-cn": zhipu,
  huggingface,
  minimax,
  "minimax-cn": minimax,
  novita,
  siliconflow,
  stepfun,
  together,
};
const monoLogos: Record<string, string> = {
  anthropic,
  codex: openai,
  deepinfra,
  glm: zai,
  kimi,
  "kimi-cn": kimi,
  longcat,
  mimo,
  ollama,
  openai,
  openrouter,
  vercel,
  xai,
};

// A paired harness, such as "withclaude-minimax", shows its vendor's mark.
const PAIRED_PREFIX = /^with(?:claude|codex)-/;

export function ProviderIcon({
  provider: id,
  class: className = "h-3.5 w-3.5",
}: {
  provider: string;
  class?: string;
}) {
  const provider =
    colourLogos[id] || monoLogos[id] ? id : id.replace(PAIRED_PREFIX, "");
  if (colourLogos[provider]) {
    return (
      <img
        src={colourLogos[provider]}
        alt=""
        aria-hidden="true"
        class={`flex-none ${className}`}
      />
    );
  }
  if (monoLogos[provider]) {
    return (
      <span
        aria-hidden="true"
        class={`grid flex-none place-items-center [&>svg]:h-full [&>svg]:w-full ${className}`}
        dangerouslySetInnerHTML={{ __html: monoLogos[provider] }}
      />
    );
  }
  return <Bot class={`flex-none ${className}`} aria-hidden="true" />;
}
