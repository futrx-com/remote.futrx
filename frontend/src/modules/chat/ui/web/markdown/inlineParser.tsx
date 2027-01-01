import type { MouseEvent as ReactMouseEvent } from "react";
import { MediaPreview } from "@/modules/chat/ui/web/files/MediaPreview.tsx";
import type { useFile } from "@/core/hooks/useFile.ts";
import type { useWorkspaceLink } from "@/modules/chat/hooks/useWorkspaceLink.ts";
import type { useExtractImageSyntax } from "@/modules/chat/hooks/useExtractImageSyntax.ts";
import type { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import type { WorkspaceLinkContext } from "@/modules/chat/hooks/useWorkspaceLink.ts";
import { type ReactNode } from "react";
import { openMediaViewer } from "@/modules/chat/hooks/useMediaViewer.ts";

import { isChatMediaOpenUrl } from "@/core/constants/routes.ts";

const urlPattern = /^https?:\/\/[^\s<]+/;

export interface InlineRenderContext extends WorkspaceLinkContext {
  isRtl?: boolean;
}

export function createInlineRenderer({
  findImageSyntaxAt,
  fileService,
  isRtlText,
  splitBidiSegments,
  hasLtrText,
  internalPathOpenUrl,
  isSandboxLink,
}: {
  findImageSyntaxAt: ReturnType<
    typeof useExtractImageSyntax
  >["findImageSyntaxAt"];
  fileService: ReturnType<typeof useFile>["fileService"];
  isRtlText: ReturnType<typeof useBidi>["isRtlText"];
  splitBidiSegments: ReturnType<typeof useBidi>["splitBidiSegments"];
  hasLtrText: ReturnType<typeof useBidi>["hasLtrText"];
  internalPathOpenUrl: ReturnType<
    typeof useWorkspaceLink
  >["internalPathOpenUrl"];
  isSandboxLink: ReturnType<typeof useWorkspaceLink>["isSandboxLink"];
}) {
  function renderInline(
    text: string,
    keyPrefix: string,
    context: InlineRenderContext = {},
  ): ReactNode[] {
    const nodes: ReactNode[] = [];
    let plain = "";
    let index = 0;

    const flush = () => {
      if (!plain) return;
      nodes.push(...renderPlainText(plain, keyPrefix, nodes.length, context));
      plain = "";
    };

    const addWrapped = (
      tag: "strong" | "em" | "del",
      content: string,
      markerLength: number,
      end: number,
    ) => {
      flush();
      const key = `${keyPrefix}-${nodes.length}`;
      nodes.push(renderWrappedText(tag, content, key, context));
      index = end + markerLength;
    };

    while (index < text.length) {
      if (text[index] === "`") {
        const end = text.indexOf("`", index + 1);
        if (end > index + 1) {
          flush();
          nodes.push(
            <code
              key={`${keyPrefix}-${nodes.length}`}
              dir="ltr"
              style={{ unicodeBidi: "isolate" }}
              className="bg-tint-strong text-ink-100 px-1 py-0.5 rounded text-[12.5px] font-mono break-all [overflow-wrap:anywhere]"
            >
              {text.slice(index + 1, end)}
            </code>,
          );
          index = end + 1;
          continue;
        }
      }

      if (text.startsWith("**", index)) {
        const end = text.indexOf("**", index + 2);
        if (end > index + 2) {
          addWrapped("strong", text.slice(index + 2, end), 2, end);
          continue;
        }
      }
      if (text.startsWith("~~", index)) {
        const end = text.indexOf("~~", index + 2);
        if (end > index + 2) {
          addWrapped("del", text.slice(index + 2, end), 2, end);
          continue;
        }
      }
      if (text[index] === "*" && text[index + 1] !== "*") {
        const end = text.indexOf("*", index + 1);
        if (end > index + 1) {
          addWrapped("em", text.slice(index + 1, end), 1, end);
          continue;
        }
      }

      if (text[index] === "!" && text[index + 1] === "[") {
        // ![alt](src) — markdown image syntax. Supports the same href rules
        // as `[label](href)` (http, absolute paths, internal chat/IDE URLs).
        // Bare `!` (no following `[`) is treated as a literal character.
        const found = findImageSyntaxAt(text, index);
        if (found) {
          const src = safeHref(found.src, context);
          if (src) {
            flush();
            const key = `${keyPrefix}-img-${nodes.length}`;
            nodes.push(renderImage(src, found.alt, found.src, key));
            index = found.end;
            continue;
          }
          if (isSandboxLink(found.src)) {
            plain += found.alt;
            index = found.end;
            continue;
          }
        }
      }

      if (text[index] === "[") {
        const labelEnd = text.indexOf("]", index + 1);
        const hrefStart = labelEnd >= 0 ? labelEnd + 1 : -1;
        if (hrefStart >= 0 && text[hrefStart] === "(") {
          const hrefEnd = text.indexOf(")", hrefStart + 1);
          if (hrefEnd > hrefStart + 1) {
            const target = text.slice(hrefStart + 1, hrefEnd);
            const href = safeHref(target, context);
            if (href) {
              flush();
              const key = `${keyPrefix}-${nodes.length}`;
              const labelText = text.slice(index + 1, labelEnd);
              if (text.trim() === text.slice(index, hrefEnd + 1)) {
                const preview = renderMediaPreview(href, labelText, key);
                if (preview) {
                  nodes.push(preview);
                  index = hrefEnd + 1;
                  continue;
                }
              }
              const isLtr = isLtrOnly(labelText);
              nodes.push(
                <a
                  key={key}
                  href={href}
                  target="_blank"
                  rel="noopener noreferrer"
                  dir={isLtr ? "ltr" : undefined}
                  style={isLtr ? { unicodeBidi: "isolate" } : undefined}
                  className="text-[var(--link)] underline-offset-2 hover:underline break-all [overflow-wrap:anywhere]"
                  onClick={(event) => maybeOpenMediaViewer(event, href)}
                >
                  {renderInline(
                    labelText,
                    key,
                    isLtr ? { ...context, isRtl: false } : context,
                  )}
                </a>,
              );
              index = hrefEnd + 1;
              continue;
            }
            if (isSandboxLink(target)) {
              plain += text.slice(index + 1, labelEnd);
              index = hrefEnd + 1;
              continue;
            }
          }
        }
      }

      const url = text.slice(index).match(urlPattern)?.[0];
      if (url) {
        const href = trimTrailingUrlPunctuation(url);
        flush();
        nodes.push(
          <a
            key={`${keyPrefix}-${nodes.length}`}
            href={href}
            target="_blank"
            rel="noopener noreferrer"
            dir="ltr"
            style={{ unicodeBidi: "isolate" }}
            className="text-[var(--link)] underline-offset-2 hover:underline break-all [overflow-wrap:anywhere]"
          >
            {href}
          </a>,
        );
        index += href.length;
        continue;
      }

      plain += text[index];
      index++;
    }

    flush();
    return nodes;
  }

  function renderImage(
    src: string,
    alt: string,
    rawSrc: string,
    key: string,
  ): ReactNode {
    const preview = renderMediaPreview(src, alt, key, rawSrc, alt || "image");
    if (preview) return preview;
    return (
      <a
        key={key}
        href={src}
        target="_blank"
        rel="noopener noreferrer"
        className="my-1 inline-flex max-w-full overflow-hidden rounded-lg border border-line bg-surface"
        title={rawSrc}
      >
        <img
          src={src}
          alt={alt || rawSrc}
          loading="lazy"
          className="block max-w-full max-h-72 object-contain bg-surface"
        />
      </a>
    );
  }

  function renderMediaPreview(
    url: string,
    alt: string,
    key: string,
    title?: string,
    fallbackName?: string,
  ) {
    const item = mediaViewerItem(url, fallbackName);
    if (!item || (item.kind !== "image" && item.kind !== "video")) return null;
    return (
      <MediaPreview
        key={key}
        url={item.url}
        name={item.name}
        kind={item.kind}
        alt={alt}
        title={title ?? item.name}
      />
    );
  }

  function renderPlainText(
    text: string,
    keyPrefix: string,
    nodeOffset: number,
    context: InlineRenderContext,
  ): ReactNode[] {
    if (!context.isRtl && !isRtlText(text)) return [text];

    const nodes: ReactNode[] = [];
    for (const segment of splitBidiSegments(text)) {
      if (segment.isLtr) {
        nodes.push(
          <span
            key={`${keyPrefix}-bidi-${nodeOffset + nodes.length}`}
            dir="ltr"
            style={{ unicodeBidi: "isolate" }}
          >
            {segment.text}
          </span>,
        );
      } else if (segment.text) {
        nodes.push(segment.text);
      }
    }
    return nodes;
  }

  function renderWrappedText(
    tag: "strong" | "em" | "del",
    content: string,
    key: string,
    context: InlineRenderContext,
  ) {
    const isLtr = isLtrOnly(content);
    const children = renderInline(
      content,
      key,
      isLtr ? { ...context, isRtl: false } : context,
    );
    const props = isLtr
      ? { dir: "ltr" as const, style: { unicodeBidi: "isolate" as const } }
      : {};

    if (tag === "strong")
      return (
        <strong key={key} {...props}>
          {children}
        </strong>
      );
    if (tag === "em")
      return (
        <em key={key} {...props}>
          {children}
        </em>
      );
    return (
      <del key={key} {...props}>
        {children}
      </del>
    );
  }

  function isLtrOnly(text: string): boolean {
    return !isRtlText(text) && hasLtrText(text);
  }

  function safeHref(raw: string, context: InlineRenderContext): string | null {
    const href = raw.trim();
    const internalHref = internalPathOpenUrl(href, context);
    if (internalHref) return internalHref;
    if (
      href.startsWith("https://") ||
      href.startsWith("http://") ||
      href.startsWith("mailto:") ||
      href.startsWith("/") ||
      href.startsWith("#")
    ) {
      return href;
    }
    return null;
  }

  function trimTrailingUrlPunctuation(url: string): string {
    return url.replace(/[),.;:!?]+$/, "");
  }

  // Media links produced by internalPathOpenUrl point at the inline media-open
  // endpoint; render those in the in-app viewer instead of a new tab. Modified
  // clicks (cmd/ctrl/shift/middle) keep the browser's default behavior.
  function maybeOpenMediaViewer(event: ReactMouseEvent, href: string): void {
    if (event.defaultPrevented) return;
    if (
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey
    )
      return;
    const item = mediaViewerItem(href);
    if (!item) return;
    event.preventDefault();
    openMediaViewer(item);
  }

  function mediaViewerItem(url: string, fallbackName = "") {
    if (!isChatMediaOpenUrl(url)) return null;
    const name = mediaOpenFileName(url) || fallbackName;
    const kind = name ? fileService.viewableMediaKind(name) : null;
    return kind ? { url, name, kind } : null;
  }

  function mediaOpenFileName(href: string): string {
    try {
      const url = new URL(href, window.location.origin);
      const path = url.searchParams.get("path") || "";
      const base = path.split("/").pop() || "";
      // Paths may carry :line or :line:column suffixes — strip them for display.
      return base.replace(/(:\d+){1,2}$/, "");
    } catch {
      return "";
    }
  }

  return renderInline;
}
