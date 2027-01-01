import { Linking } from "react-native";
import { MediaPreview } from "@/modules/chat/ui/mobile/files/MediaPreview.tsx";
import { Span } from "@/core/ui/mobile/Dom";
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
  absoluteUrl,
}: {
  /** Native has no page origin, so server-relative links resolve against the server's. */
  absoluteUrl: (href: string) => string;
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
            <Span
              key={`${keyPrefix}-${nodes.length}`}
              className="bg-tint-strong text-[12.5px] font-mono text-ink-100"
            >
              {text.slice(index + 1, end)}
            </Span>,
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
                <Span
                  key={key}
                  className="text-[var(--link)]"
                  onClick={() => openLink(href)}
                >
                  {renderInline(
                    labelText,
                    key,
                    isLtr ? { ...context, isRtl: false } : context,
                  )}
                </Span>,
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
          <Span
            key={`${keyPrefix}-${nodes.length}`}
            className="text-[var(--link)]"
            onClick={() => openLink(href)}
          >
            {href}
          </Span>,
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
      <Span
        key={key}
        className="text-[var(--link)]"
        onClick={() => openLink(src)}
      >
        {alt || rawSrc}
      </Span>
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
        url={absoluteUrl(item.url)}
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
          <Span key={`${keyPrefix}-bidi-${nodeOffset + nodes.length}`}>
            {segment.text}
          </Span>,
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
    const style =
      tag === "strong"
        ? "font-semibold text-ink-50"
        : tag === "em"
          ? "italic"
          : "line-through";
    return (
      <Span key={key} className={style}>
        {children}
      </Span>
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
  // endpoint; those open in the in-app viewer, every other link in the browser.
  function openLink(href: string): void {
    const target = absoluteUrl(href);
    const item = mediaViewerItem(href);
    if (item) {
      openMediaViewer({ ...item, url: absoluteUrl(item.url) });
      return;
    }
    void Linking.openURL(target).catch(() => {});
  }

  function mediaViewerItem(url: string, fallbackName = "") {
    if (!isChatMediaOpenUrl(url)) return null;
    const name = mediaOpenFileName(url) || fallbackName;
    const kind = name ? fileService.viewableMediaKind(name) : null;
    return kind ? { url, name, kind } : null;
  }

  function mediaOpenFileName(href: string): string {
    try {
      const url = new URL(absoluteUrl(href));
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
