import { useBlockParser } from "@/modules/chat/hooks/web/useBlockParser.web.ts";
import { useMemo } from "preact/hooks";
import { useStreamingTextState } from "@/modules/chat/hooks/web/useStreamingTextState.web.ts";
import { MarkdownBlocks } from "@/modules/chat/ui/web/markdown/Markdown.web.tsx";

import { BlockStreamingText } from "@/modules/chat/ui/web/messages/BlockStreamingText.web.tsx";
import { TokenStreamingText } from "@/modules/chat/ui/web/messages/TokenStreamingText.web.tsx";

interface Props {
  text: string;
  streaming: boolean;
  chatId?: string;
  cwd?: string;
  presentation?: "blocks" | "tokens";
  hydrated?: boolean;
}

export function StreamingText(props: Props) {
  const state = useStreamingTextState(props);
  if (state.hydrated) return <HydratedText {...props} />;

  const currentProps = { ...props, streaming: state.active };
  return state.presentation === "blocks" ? (
    <BlockStreamingText {...currentProps} />
  ) : (
    <TokenStreamingText {...currentProps} />
  );
}

function HydratedText({ text, chatId, cwd }: Props) {
  const { parseMarkdown } = useBlockParser();

  const blocks = useMemo(() => parseMarkdown(text), [text]);
  return (
    <MarkdownBlocks
      blocks={blocks}
      chatId={chatId}
      cwd={cwd}
      streaming={false}
    />
  );
}
