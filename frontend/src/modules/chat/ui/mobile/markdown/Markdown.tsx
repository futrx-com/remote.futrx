import { ScrollView } from "react-native";
import { CopyButton } from "@/modules/chat/ui/mobile/messages/CopyButton.tsx";
import { DataTable } from "./DataTable.tsx";
import { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import { useBlockParser } from "@/modules/chat/hooks/useBlockParser.ts";
import { useMermaidSupport } from "@/modules/chat/hooks/useMermaidSupport.ts";
import { useFile } from "@/core/hooks/useFile.ts";
import { useMobileRemote } from "@/core/hooks/useMobileRemote.mobile.ts";
import { useWorkspaceLink } from "@/modules/chat/hooks/useWorkspaceLink.ts";
import { useExtractImageSyntax } from "@/modules/chat/hooks/useExtractImageSyntax.ts";
import { memo } from "react";
import { useMemo } from "react";
import { useWorkspaceFileUrl } from "@/modules/applications/hooks/useWorkspaceFileUrl.ts";

import { highlightCode } from "@/modules/chat/ui/mobile/markdown/highlight.tsx";
import {
  createInlineRenderer,
  type InlineRenderContext,
} from "@/modules/chat/ui/mobile/markdown/inlineParser.tsx";
import type { MarkdownBlock } from "@/modules/chat/models/markdown.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";

import { MermaidBlock } from "@/modules/chat/ui/mobile/markdown/MermaidBlock.tsx";

export function Markdown({
  children,
  chatId,
  cwd,
}: {
  children: string;
  chatId?: string;
  cwd?: string;
}) {
  const { isRtlText } = useBidi();
  const { parseMarkdown } = useBlockParser();
  const renderBlock = useMarkdownRenderer();

  const openFileUrl = useWorkspaceFileUrl();
  const docIsRtl = isRtlText(children);
  const blocks = useMemo(() => parseMarkdown(children), [children]);
  const context: MarkdownRenderContext = { chatId, cwd, openFileUrl, docIsRtl };
  return (
    <>
      {blocks.map((block, index) => renderBlock(block, `md-${index}`, context))}
    </>
  );
}

// Stable component types and keys keep mounted blocks through deltas and
// completion, as on web; native has no height-reveal to run.
export function MarkdownBlocks({
  blocks,
  chatId,
  cwd,
  streaming,
}: {
  blocks: MarkdownBlock[];
  chatId?: string;
  cwd?: string;
  streaming: boolean;
}) {
  const openFileUrl = useWorkspaceFileUrl();
  return (
    <>
      {blocks.map((block, index) => (
        <StableMarkdownBlock
          key={`md-${index}`}
          block={block}
          chatId={chatId}
          cwd={cwd}
          streaming={streaming}
          openFileUrl={openFileUrl}
        />
      ))}
    </>
  );
}

const StableMarkdownBlock = memo(
  function StableMarkdownBlock({
    block,
    chatId,
    cwd,
    streaming,
    openFileUrl,
  }: {
    block: MarkdownBlock;
    chatId?: string;
    cwd?: string;
    streaming: boolean;
    openFileUrl: NonNullable<InlineRenderContext["openFileUrl"]>;
  }) {
    const renderBlock = useMarkdownRenderer();
    return renderBlock(block, "block", { chatId, cwd, openFileUrl }, streaming);
  },
  (previous, next) =>
    previous.chatId === next.chatId &&
    previous.cwd === next.cwd &&
    previous.openFileUrl === next.openFileUrl &&
    JSON.stringify(previous.block) === JSON.stringify(next.block),
);

interface MarkdownRenderContext extends InlineRenderContext {
  docIsRtl?: boolean;
  isRtl?: boolean;
}

function useMarkdownRenderer() {
  const { isRtlText, getTextAlignClass, hasLtrText, splitBidiSegments } =
    useBidi();
  const { isMermaidLanguage } = useMermaidSupport();
  const { fileService } = useFile();
  const { internalPathOpenUrl } = useWorkspaceLink();
  const { findImageSyntaxAt } = useExtractImageSyntax();
  const { origin } = useMobileRemote();
  const renderInline = createInlineRenderer({
    fileService,
    internalPathOpenUrl,
    findImageSyntaxAt,
    hasLtrText,
    isRtlText,
    splitBidiSegments,
    absoluteUrl: (href) => (href.startsWith("/") ? `${origin()}${href}` : href),
  });
  return createMarkdownRenderer({
    renderInline,
    isRtlText,
    getTextAlignClass,
    isMermaidLanguage,
  });
}

function createMarkdownRenderer({
  isRtlText,
  getTextAlignClass,
  isMermaidLanguage,
  renderInline,
}: {
  isRtlText: ReturnType<typeof useBidi>["isRtlText"];
  getTextAlignClass: ReturnType<typeof useBidi>["getTextAlignClass"];
  isMermaidLanguage: ReturnType<typeof useMermaidSupport>["isMermaidLanguage"];
  renderInline: ReturnType<typeof createInlineRenderer>;
}) {
  function renderBlock(
    block: MarkdownBlock,
    key: string,
    context: MarkdownRenderContext,
    streaming = false,
  ) {
    switch (block.type) {
      case "paragraph":
        return renderParagraph(block.text, key, context);
      case "heading":
        return renderHeading(block.level, block.text, key, context);
      case "code":
        return renderCode(block, key);
      case "blockquote":
        return renderBlockquote(block, key, context);
      case "list":
        return renderList(block, key, context);
      case "table":
        return renderTable(block, key, context, streaming);
      case "hr":
        return <Div key={key} className="my-3 border-t border-line" />;
    }
  }

  function renderParagraph(
    text: string,
    key: string,
    context: MarkdownRenderContext,
  ) {
    const isRtl = isRtlText(text);
    return (
      <Span
        key={key}
        className={`my-1.5 leading-relaxed ${getTextAlignClass(text)}`}
      >
        {renderInline(text, key, { ...context, isRtl })}
      </Span>
    );
  }

  function renderCode(
    block: Extract<MarkdownBlock, { type: "code" }>,
    key: string,
  ) {
    // Mermaid blocks opt out of the standard code renderer and render as a live
    // diagram instead. Keeping the gate inside renderCode means the inline lexer
    // never needs to learn about mermaid.
    if (isMermaidLanguage(block.lang)) {
      return <MermaidBlock key={key} source={block.text} idHint={block.lang} />;
    }
    return (
      <Div
        key={key}
        className="my-3 overflow-hidden rounded-lg border border-line bg-surface text-left"
      >
        <Div className="min-h-9 flex-row items-center justify-between gap-2 border-b border-line bg-tint py-1 pl-3.5 pr-1.5">
          <Span className="font-mono text-[11.5px] text-ink-400">
            {block.lang || "text"}
          </Span>
          <CopyButton text={() => block.text} label="Copy code" />
        </Div>
        <ScrollView horizontal nestedScrollEnabled>
          <Span className="p-3 font-mono text-[12.5px] leading-relaxed text-left text-[var(--code-plain)]">
            {highlightCode(block.text, block.lang)}
          </Span>
        </ScrollView>
      </Div>
    );
  }

  function renderBlockquote(
    block: Extract<MarkdownBlock, { type: "blockquote" }>,
    key: string,
    context: MarkdownRenderContext,
  ) {
    const hasRtl = block.children.some(
      (child) =>
        "text" in child &&
        typeof child.text === "string" &&
        isRtlText(child.text),
    );
    const borderClass = hasRtl
      ? "border-r-2 border-accent-blue/45 pr-3 text-right"
      : "border-l-2 border-accent-blue/45 pl-3 text-left";
    const blockquoteContext = { ...context, isRtl: hasRtl };

    return (
      <Div
        key={key}
        className={`${borderClass} my-2 min-w-0 text-ink-200 italic`}
      >
        {block.children.map((child, index) =>
          renderBlock(child, `${key}-q-${index}`, blockquoteContext),
        )}
      </Div>
    );
  }

  function renderTable(
    block: Extract<MarkdownBlock, { type: "table" }>,
    key: string,
    context: MarkdownRenderContext,
    streaming: boolean,
  ) {
    return (
      <Div key={key} className="max-w-full">
        <DataTable
          header={block.header}
          rows={block.rows}
          sortable={!streaming}
          renderCell={(cell, cellKey, isRtl) =>
            renderInline(cell, `${key}-${cellKey}`, { ...context, isRtl })
          }
        />
      </Div>
    );
  }

  function renderHeading(
    level: 1 | 2 | 3 | 4 | 5 | 6,
    text: string,
    key: string,
    context: MarkdownRenderContext,
  ) {
    const isRtl = isRtlText(text);
    const align = getTextAlignClass(text);
    const headingContext = { ...context, isRtl };
    const size =
      level === 1
        ? "mb-1.5 mt-3 text-xl font-bold"
        : level === 2
          ? "mb-1.5 mt-3 text-lg font-bold"
          : "mb-1 mt-2 text-base font-bold";
    return (
      <Span key={key} accessibilityRole="header" className={`${size} ${align}`}>
        {renderInline(text, key, headingContext)}
      </Span>
    );
  }

  function renderList(
    block: Extract<MarkdownBlock, { type: "list" }>,
    key: string,
    context: MarkdownRenderContext,
  ) {
    const isRtl =
      !!context.docIsRtl || block.items.some((item) => isRtlText(item.text));
    const align = isRtl ? "text-right" : "text-left";
    const start = block.start ?? 1;
    return (
      <Div
        key={key}
        className={`my-2 gap-0.5 ${isRtl ? "pr-5" : "pl-5"}`}
        style={{ direction: isRtl ? "rtl" : "ltr" }}
      >
        {block.items.map((item, index) => {
          const content = renderInline(item.text, `${key}-li-${index}`, {
            ...context,
            isRtl,
          });
          return (
            <Div
              key={index}
              className={`flex-row items-start gap-2 ${item.checked === undefined ? "" : isRtl ? "-mr-5" : "-ml-5"}`}
            >
              {item.checked !== undefined ? (
                <Div
                  className={`mt-1 h-3.5 w-3.5 flex-none items-center justify-center rounded-[3px] border border-line-strong ${item.checked ? "bg-accent-blue" : ""}`}
                >
                  {item.checked && (
                    <Span className="text-[9px] font-bold text-on-accent">
                      ✓
                    </Span>
                  )}
                </Div>
              ) : (
                <Span className="w-4 flex-none text-right">
                  {block.ordered ? `${start + index}.` : "•"}
                </Span>
              )}
              <Span className={`min-w-0 flex-1 ${align}`}>{content}</Span>
            </Div>
          );
        })}
      </Div>
    );
  }

  return renderBlock;
}
