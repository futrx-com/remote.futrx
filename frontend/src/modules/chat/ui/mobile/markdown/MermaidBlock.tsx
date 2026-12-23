import { createElement } from "react";
import { Modal, ScrollView, View, useWindowDimensions } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { palette } from "@/styles/theme";
import { themeVars } from "@/styles/themeVars";
import { useMermaidDiagram } from "@/modules/chat/hooks/useMermaidDiagram.mobile.ts";
import { SafeArea } from "@/core/ui/mobile/SafeArea.tsx";
import { ZoomViewport } from "@/modules/chat/ui/mobile/files/ZoomViewport.tsx";
import { useState } from "react";
import { CopyButton } from "@/modules/chat/ui/mobile/messages/CopyButton.tsx";
import { AlertTriangle, Maximize, X } from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";

// Mermaid draws into a DOM node, which native does not have, so a diagram
// here is its source with the same copy and full-view controls.
export function MermaidBlock({
  source,
  idHint,
}: {
  source: string;
  idHint?: string;
}) {
  const theme = useTheme();
  const { height } = useWindowDimensions();
  const outcome = useMermaidDiagram(source);
  const [expanded, setExpanded] = useState(false);

  const viewer = (
    <>
      <Div className="flex-none flex-row items-center justify-end gap-1 px-2 pt-2">
        <CopyButton
          className={expanded ? "h-10 w-10" : undefined}
          label="Copy diagram source"
          text={() => source}
        />
        <Button
          className={`${expanded ? "h-10 w-10" : "h-7 w-7"} items-center justify-center rounded-lg text-ink-200`}
          label={expanded ? "Collapse diagram" : "Expand diagram"}
          accessibilityState={{ expanded }}
          onClick={() => setExpanded(!expanded)}
        >
          <IcoOf
            as={expanded ? X : Maximize}
            className={expanded ? "h-5 w-5" : "h-4 w-4"}
          />
        </Button>
      </Div>
      <ZoomViewport diagram={expanded ? "fullscreen" : "inline"} key={source}>
        {outcome.status === "rendered" && outcome.svg ? (
          // The drawn diagram is an SVG string, host markup in the browser.
          createElement("div", {
            dir: "ltr",
            className: "mermaid-svg-host",
            style: {
              display: "flex",
              width: "100%",
              height: "100%",
              minWidth: 0,
              overflow: "hidden",
              alignItems: "center",
              justifyContent: "center",
              padding: 12,
              boxSizing: "border-box",
            },
            dangerouslySetInnerHTML: {
              // Fit the drawing to the view, as web's `[&_svg]:!w-full` does.
              __html: outcome.svg.replace(/<svg\b[^>]*>/, (tag) =>
                tag
                  .replace(/\sstyle="[^"]*"/, "")
                  .replace(
                    "<svg",
                    '<svg style="width:100%;height:100%;max-width:100%"',
                  ),
              ),
            },
          })
        ) : (
          <ScrollView horizontal nestedScrollEnabled>
            <Span className="p-3 font-mono text-[12.5px] leading-relaxed text-ink-100">
              {source}
            </Span>
          </ScrollView>
        )}
      </ZoomViewport>
    </>
  );
  return (
    <Div
      className="my-3 overflow-hidden rounded-lg border border-line bg-surface"
      accessibilityLabel={idHint ? `${idHint} diagram` : "Mermaid diagram"}
    >
      {outcome.status !== "rendered" && (
        <Div
          className={`flex-row items-center gap-1.5 px-3 py-1.5 ${outcome.status === "loading" ? "bg-tint" : "bg-accent-red/15"}`}
        >
          <IcoOf
            as={AlertTriangle}
            className={`h-3.5 w-3.5 ${outcome.status === "loading" ? "text-ink-300" : "text-accent-red"}`}
          />
          <Span
            className={`flex-1 text-[11.5px] ${outcome.status === "loading" ? "text-ink-300" : "text-accent-red"}`}
          >
            {outcome.status === "loading"
              ? "Rendering diagram…"
              : outcome.status === "error"
                ? `Diagram failed to render (${outcome.error ?? "unknown error"}).`
                : "Diagrams draw on the web app; this is the diagram's source."}
          </Span>
        </Div>
      )}
      <Div style={{ height: Math.min(480, Math.max(280, height * 0.42)) }}>
        {expanded ? null : viewer}
      </Div>
      {expanded && (
        <Modal animationType="fade" onRequestClose={() => setExpanded(false)}>
          <View
            style={[
              { flex: 1, backgroundColor: theme.surface },
              themeVars[theme === palette.dark ? "dark" : "light"],
            ]}
          >
            <SafeArea>{viewer}</SafeArea>
          </View>
        </Modal>
      )}
    </Div>
  );
}
