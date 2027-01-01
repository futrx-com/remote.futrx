import type { ReactNode } from "react";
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
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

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
    <Prose>
      {blocks.map((block, index) => (
        <Spaced key={`md-${index}`} block={block} first={index === 0}>
          {renderBlock(block, `md-${index}`, context)}
        </Spaced>
      ))}
    </Prose>
  );
}

/** `.codex-prose`: 15px text at 1.72 leading in the reply colour. */
function Prose({ children }: { children: ReactNode }) {
  return (
    <Div className="min-w-0 max-w-full text-[15px] leading-[25.8px] text-ink-100">
      {children}
    </Div>
  );
}

/** `.codex-prose > * + *`: .85em between blocks, headings get 1.6em. */
function Spaced({
  block,
  first,
  children,
}: {
  block: MarkdownBlock;
  first: boolean;
  children: ReactNode;
}) {
  const heading =
    block.type === "heading"
      ? ({ 1: 19.5, 2: 17.25 }[block.level as number] ?? 15.3)
      : 0;
  const gap = heading ? heading * 1.6 : 12.75;
  return <Div style={{ marginTop: first ? 0 : gap }}>{children}</Div>;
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
    <Prose>
      {blocks.map((block, index) => (
        <Spaced key={`md-${index}`} block={block} first={index === 0}>
          <StableMarkdownBlock
            block={block}
            chatId={chatId}
            cwd={cwd}
            streaming={streaming}
            openFileUrl={openFileUrl}
          />
        </Spaced>
      ))}
    </Prose>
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
  const { internalPathOpenUrl, isSandboxLink } = useWorkspaceLink();
  const { findImageSyntaxAt } = useExtractImageSyntax();
  const { origin, endpoint } = useMobileRemote();
  const renderInline = createInlineRenderer({
    fileService,
    internalPathOpenUrl,
    isSandboxLink,
    findImageSyntaxAt,
    hasLtrText,
    isRtlText,
    splitBidiSegments,
    absoluteUrl: (href) =>
      href.startsWith("/") ? endpoint(origin(), href) : href,
  });
  return createMarkdownRenderer({
    markerColor: useTheme().subtle,
    renderInline,
    isRtlText,
    getTextAlignClass,
    isMermaidLanguage,
  });
}

function createMarkdownRenderer({
  markerColor,
  isRtlText,
  getTextAlignClass,
  isMermaidLanguage,
  renderInline,
}: {
  markerColor: string;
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
        return <Div key={key} className="border-t border-line" />;
    }
  }

  function renderParagraph(
    text: string,
    key: string,
    context: MarkdownRenderContext,
  ) {
    const isRtl = isRtlText(text);
    return (
      <Span key={key} className={`leading-[25.5px] ${getTextAlignClass(text)}`}>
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
        className="overflow-hidden rounded-lg border border-line bg-surface text-left"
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
      <Div key={key} className={`${borderClass} min-w-0 text-ink-200 italic`}>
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
        ? "text-[19.5px] leading-[25.35px]"
        : level === 2
          ? "text-[17.25px] leading-[22.4px]"
          : "text-[15.3px] leading-[19.9px]";
    return (
      <Span
        key={key}
        accessibilityRole="header"
        className={`${size} font-semibold tracking-[-0.01em] text-ink-50 ${align}`}
      >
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
        className={isRtl ? "pr-5" : "pl-5"}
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
              className={`flex-row items-start ${index > 0 ? "mt-0.5" : ""} ${item.checked === undefined ? "" : isRtl ? "-mr-5" : "-ml-5"}`}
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
                <Div className="w-5 flex-none" style={{ height: 25.2 }}>
                  {block.ordered ? (
                    <Span
                      className={`leading-[25.2px] text-ink-400 ${isRtl ? "text-left" : "text-right"}`}
                      style={{ [isRtl ? "paddingLeft" : "paddingRight"]: 6 }}
                    >
                      {`${start + index}.`}
                    </Span>
                  ) : (
                    // A 6px disc in the marker colour, as `list-disc` on web.
                    <Div
                      style={{
                        position: "absolute",
                        top: 9.6,
                        [isRtl ? "right" : "left"]: 6,
                        width: 6,
                        height: 6,
                        borderRadius: 3,
                        backgroundColor: markerColor,
                      }}
                    />
                  )}
                </Div>
              )}
              <Span className={`min-w-0 flex-1 leading-[25.2px] ${align}`}>
                {content}
              </Span>
            </Div>
          );
        })}
      </Div>
    );
  }

  return renderBlock;
}
