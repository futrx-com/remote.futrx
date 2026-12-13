import { Bot } from "@/core/ui/icons.tsx";
import antigravity from "@/core/ui/providers/antigravity.svg";
import claude from "@/core/ui/providers/claude.svg";
import kimi from "./providers/kimi.svg?raw";
import minimax from "@/core/ui/providers/minimax.svg";
import openai from "./providers/openai.svg?raw";

// An agent is recognised by its own mark. Colour logos load as images, which
// keeps the ids inside them out of the page; one-colour logos are inlined so
// they take the surrounding text colour. These are bundled files, never input.
const colourLogos: Record<string, string> = { antigravity, claude, minimax };
const monoLogos: Record<string, string> = { codex: openai, kimi };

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
