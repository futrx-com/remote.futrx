import { type ReactNode } from "react";
import { Span } from "@/core/ui/mobile/Dom";
import { useCodeTokens } from "@/modules/chat/hooks/useCodeTokens.ts";

// Coloured by the theme's code variables, as theme.css does on web.
const TOKEN_COLOR = {
  comment: "text-[var(--code-comment)]",
  keyword: "text-[var(--code-keyword)]",
  string: "text-[var(--code-string)]",
  number: "text-[var(--code-number)]",
  literal: "text-[var(--code-number)]",
  addition: "text-[var(--code-added)]",
  deletion: "text-[var(--code-removed)]",
  meta: "text-[var(--code-meta)]",
} as const;

export function highlightCode(code: string, lang?: string): ReactNode {
  const { codeTokens } = useCodeTokens();
  const tokens = codeTokens(code, lang);
  if (!tokens) return code;
  return tokens.map((token, index) => {
    if (typeof token === "string") return token;
    return (
      <Span key={index} className={TOKEN_COLOR[token.kind]}>
        {token.text}
      </Span>
    );
  });
}
