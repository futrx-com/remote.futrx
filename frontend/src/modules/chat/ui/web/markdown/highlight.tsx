import { type ReactNode } from "react";
import { useCodeTokens } from "@/modules/chat/hooks/useCodeTokens.ts";

export function highlightCode(code: string, lang?: string): ReactNode {
  const { codeTokens } = useCodeTokens();
  const tokens = codeTokens(code, lang);
  if (!tokens) return code;
  return tokens.map((token, index) => {
    if (typeof token === "string") return token;
    return (
      <span key={index} className={`md-code-${token.kind}`}>
        {token.text}
      </span>
    );
  });
}
