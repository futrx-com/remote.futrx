import { Bot } from "@/core/ui/web/icons.web.tsx";
import antigravity from "@/core/ui/web/providers/antigravity.web.svg";
import claude from "@/core/ui/web/providers/claude.web.svg";
import deepseek from "@/core/ui/web/providers/deepseek.web.svg";
import fireworks from "@/core/ui/web/providers/fireworks.web.svg";
import huggingface from "@/core/ui/web/providers/huggingface.web.svg";
import minimax from "@/core/ui/web/providers/minimax.web.svg";
import novita from "@/core/ui/web/providers/novita.web.svg";
import siliconflow from "@/core/ui/web/providers/siliconflow.web.svg";
import stepfun from "@/core/ui/web/providers/stepfun.web.svg";
import together from "@/core/ui/web/providers/together.web.svg";
import zhipu from "@/core/ui/web/providers/zhipu.web.svg";
import anthropic from "./providers/anthropic.web.svg?raw";
import deepinfra from "./providers/deepinfra.web.svg?raw";
import kimi from "./providers/kimi.web.svg?raw";
import longcat from "./providers/longcat.web.svg?raw";
import mimo from "./providers/mimo.web.svg?raw";
import ollama from "./providers/ollama.web.svg?raw";
import openai from "./providers/openai.web.svg?raw";
import openrouter from "./providers/openrouter.web.svg?raw";
import vercel from "./providers/vercel.web.svg?raw";
import xai from "./providers/xai.web.svg?raw";
import zai from "./providers/zai.web.svg?raw";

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
  className = "h-3.5 w-3.5",
}: {
  provider: string;
  className?: string;
}) {
  const provider =
    colourLogos[id] || monoLogos[id] ? id : id.replace(PAIRED_PREFIX, "");
  if (colourLogos[provider]) {
    return (
      <img
        src={colourLogos[provider]}
        alt=""
        aria-hidden="true"
        className={`flex-none ${className}`}
      />
    );
  }
  if (monoLogos[provider]) {
    return (
      <span
        aria-hidden="true"
        className={`grid flex-none place-items-center [&>svg]:h-full [&>svg]:w-full ${className}`}
        dangerouslySetInnerHTML={{ __html: monoLogos[provider] }}
      />
    );
  }
  return <Bot className={`flex-none ${className}`} aria-hidden="true" />;
}
