import { CopyButton } from "@/modules/chat/ui/web/messages/CopyButton.tsx";
import { DataTable } from "./DataTable.tsx";
import { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import { useBlockParser } from "@/modules/chat/hooks/useBlockParser.ts";
import { useMermaidSupport } from "@/modules/chat/hooks/useMermaidSupport.ts";
import { useFile } from "@/core/hooks/useFile.ts";
import { useWorkspaceLink } from "@/modules/chat/hooks/useWorkspaceLink.ts";
import { useExtractImageSyntax } from "@/modules/chat/hooks/useExtractImageSyntax.ts";
import { cloneElement } from "react";
import { memo } from "react";
import { useMemo, useState } from "react";
import { useWorkspaceFileUrl } from "@/modules/applications/hooks/useWorkspaceFileUrl.ts";

import { highlightCode } from "@/modules/chat/ui/web/markdown/highlight.tsx";
import {
  createInlineRenderer,
  type InlineRenderContext,
} from "@/modules/chat/ui/web/markdown/inlineParser.tsx";
import type { MarkdownBlock } from "@/modules/chat/models/markdown.ts";

import { useRevealHeight } from "@/modules/chat/hooks/useRevealHeight.web.ts";

import { MermaidBlock } from "@/modules/chat/ui/web/markdown/MermaidBlock.tsx";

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

// Stable component types and keys preserve mounted blocks through deltas and
// completion, following T3 Code's ChatMarkdown renderer approach.
// Reference: https://github.com/pingdotgg/t3code/blob/10882bea739a98f11b942c20c6570eb6126dd010/apps/web/src/components/ChatMarkdown.tsx
// Each block owns its entrance animation for its entire lifetime; later tokens cannot
// remove/reapply the animation class or re-highlight completed code.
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

    const [animate] = useState(streaming);
    const contentVersion =
      block.type === "list"
        ? block.items.length
        : block.type === "table"
          ? block.rows.length + 1
          : 0;
    const elementRef = useRevealHeight<HTMLElement>(animate, contentVersion);

    const rendered = renderBlock(
      block,
      "block",
      { chatId, cwd, openFileUrl },
      animate,
    );
    return animate ? cloneElement(rendered, { ref: elementRef }) : rendered;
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
  const renderInline = createInlineRenderer({
    fileService,
    internalPathOpenUrl,
    isSandboxLink,
    findImageSyntaxAt,
    hasLtrText,
    isRtlText,
    splitBidiSegments,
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
    animate = false,
  ) {
    const reveal = animate ? " markdown-block-reveal" : "";
    switch (block.type) {
      case "paragraph":
        return renderParagraph(block.text, key, context, reveal);
      case "heading":
        return renderHeading(block.level, block.text, key, context, reveal);
      case "code":
        return renderCode(block, key, reveal);
      case "blockquote":
        return renderBlockquote(block, key, context, reveal);
      case "list":
        return renderList(block, key, context, reveal);
      case "table":
        return renderTable(block, key, context, reveal);
      case "hr":
        return <hr key={key} className={`my-3 border-line${reveal}`} />;
    }
  }

  function renderParagraph(
    text: string,
    key: string,
    context: MarkdownRenderContext,
    reveal = "",
  ) {
    const isRtl = isRtlText(text);
    return (
      <p
        key={key}
        dir={isRtl ? "rtl" : "ltr"}
        className={`my-1.5 leading-relaxed break-words [overflow-wrap:anywhere] ${getTextAlignClass(text)}${reveal}`}
      >
        {renderInline(text, key, { ...context, isRtl })}
      </p>
    );
  }

  function renderCode(
    block: Extract<MarkdownBlock, { type: "code" }>,
    key: string,
    reveal = "",
  ) {
    // Mermaid blocks opt out of the standard code renderer and render as a live
    // diagram instead. Keeping the gate inside renderCode means the inline lexer
    // never needs to learn about mermaid.
    if (isMermaidLanguage(block.lang)) {
      // Streaming reveal needs a DOM ref; MermaidBlock owns its own DOM lifecycle.
      if (reveal) {
        return (
          <div key={key} className={reveal}>
            <MermaidBlock source={block.text} idHint={block.lang} />
          </div>
        );
      }
      return <MermaidBlock key={key} source={block.text} idHint={block.lang} />;
    }
    return (
      <div
        key={key}
        dir="ltr"
        className={`relative my-3 rounded-lg border border-line bg-surface overflow-hidden text-left${reveal}`}
      >
        <div
          dir="ltr"
          data-find-skip
          className="flex min-h-9 items-center justify-between gap-2 border-b border-line bg-tint py-1 pl-3.5 pr-1.5 text-left"
        >
          <span className="font-mono text-[11.5px] text-ink-400">
            {block.lang || "text"}
          </span>
          <CopyButton text={() => block.text} label="Copy code" />
        </div>
        <pre
          dir="ltr"
          className="md-code overflow-x-auto touch-scroll-x p-3 text-[12.5px] leading-relaxed font-mono text-left"
        >
          <code dir="ltr">{highlightCode(block.text, block.lang)}</code>
        </pre>
      </div>
    );
  }

  function renderBlockquote(
    block: Extract<MarkdownBlock, { type: "blockquote" }>,
    key: string,
    context: MarkdownRenderContext,
    reveal = "",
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
      <blockquote
        key={key}
        dir={hasRtl ? "rtl" : "ltr"}
        className={`${borderClass} my-2 text-ink-200 italic min-w-0 break-words [overflow-wrap:anywhere]${reveal}`}
      >
        {block.children.map((child, index) =>
          renderBlock(child, `${key}-q-${index}`, blockquoteContext),
        )}
      </blockquote>
    );
  }

  function renderTable(
    block: Extract<MarkdownBlock, { type: "table" }>,
    key: string,
    context: MarkdownRenderContext,
    reveal = "",
  ) {
    // The wrapper is a plain element so the streaming reveal can hold a ref to it.
    return (
      <div key={key} className={`max-w-full${reveal}`}>
        <DataTable
          header={block.header}
          rows={block.rows}
          sortable={!reveal}
          renderCell={(cell, cellKey, isRtl) =>
            renderInline(cell, `${key}-${cellKey}`, { ...context, isRtl })
          }
        />
      </div>
    );
  }

  function renderHeading(
    level: 1 | 2 | 3 | 4 | 5 | 6,
    text: string,
    key: string,
    context: MarkdownRenderContext,
    reveal = "",
  ) {
    const isRtl = isRtlText(text);
    const dir = isRtl ? "rtl" : "ltr";
    const align = getTextAlignClass(text);
    const headingContext = { ...context, isRtl };
    if (level === 1) {
      return (
        <h1
          key={key}
          dir={dir}
          className={`text-xl font-bold mt-3 mb-1.5 break-words [overflow-wrap:anywhere] ${align}${reveal}`}
        >
          {renderInline(text, key, headingContext)}
        </h1>
      );
    }
    if (level === 2) {
      return (
        <h2
          key={key}
          dir={dir}
          className={`text-lg font-bold mt-3 mb-1.5 break-words [overflow-wrap:anywhere] ${align}${reveal}`}
        >
          {renderInline(text, key, headingContext)}
        </h2>
      );
    }
    return (
      <h3
        key={key}
        dir={dir}
        className={`text-base font-bold mt-2 mb-1 break-words [overflow-wrap:anywhere] ${align}${reveal}`}
      >
        {renderInline(text, key, headingContext)}
      </h3>
    );
  }

  function renderList(
    block: Extract<MarkdownBlock, { type: "list" }>,
    key: string,
    context: MarkdownRenderContext,
    reveal = "",
  ) {
    const isRtl =
      !!context.docIsRtl || block.items.some((item) => isRtlText(item.text));
    const dir = isRtl ? "rtl" : "ltr";
    const align = isRtl ? "text-right" : "text-left";
    const padding = isRtl ? "pr-5 pl-0 text-right" : "pl-5 pr-0 text-left";
    const className = `${block.ordered ? "list-decimal" : "list-disc"} list-outside ${padding} my-2 space-y-0.5${reveal}`;
    const items = block.items.map((item, index) => {
      const content = renderInline(item.text, `${key}-li-${index}`, {
        ...context,
        isRtl,
      });
      if (item.checked === undefined) {
        return (
          <li key={index} dir={dir} className={align}>
            {content}
          </li>
        );
      }
      return (
        <li
          key={index}
          dir={dir}
          className={`list-none ${isRtl ? "-mr-5" : "-ml-5"} flex items-start gap-2 ${align}`}
        >
          <input
            type="checkbox"
            checked={item.checked}
            disabled
            className="mt-1 h-3.5 w-3.5 flex-none"
          />
          <span>{content}</span>
        </li>
      );
    });

    if (block.ordered) {
      return (
        <ol key={key} dir={dir} className={className} start={block.start}>
          {items}
        </ol>
      );
    }
    return (
      <ul key={key} dir={dir} className={className}>
        {items}
      </ul>
    );
  }

  return renderBlock;
}
