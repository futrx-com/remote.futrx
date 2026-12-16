import { useBlockParser } from "@/modules/chat/hooks/web/useBlockParser.web.ts";
import { useMemo, useRef } from "preact/hooks";
import { MarkdownBlocks } from "@/modules/chat/ui/web/markdown/Markdown.web.tsx";

interface BlockStreamingTextProps {
  text: string;
  streaming: boolean;
  chatId?: string;
  cwd?: string;
}

export function BlockStreamingText({
  text,
  streaming,
  chatId,
  cwd,
}: BlockStreamingTextProps) {
  const { parseStreamingMarkdown } = useBlockParser();

  const blocks = useMemo(
    () => parseStreamingMarkdown(text, !streaming),
    [text, streaming],
  );
  const hasStreamed = useRef(streaming);
  if (streaming) hasStreamed.current = true;
  return (
    <MarkdownBlocks
      blocks={blocks}
      chatId={chatId}
      cwd={cwd}
      streaming={hasStreamed.current}
    />
  );
}
