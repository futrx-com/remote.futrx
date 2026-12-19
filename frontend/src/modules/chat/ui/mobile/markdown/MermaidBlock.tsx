import { Modal, ScrollView } from "react-native";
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
        <ScrollView horizontal nestedScrollEnabled>
          <Span className="p-3 font-mono text-[12.5px] leading-relaxed text-ink-100">
            {source}
          </Span>
        </ScrollView>
      </ZoomViewport>
    </>
  );
  return (
    <Div
      className="my-3 overflow-hidden rounded-lg border border-line bg-surface"
      accessibilityLabel={idHint ? `${idHint} diagram` : "Mermaid diagram"}
    >
      <Div className="flex-row items-center gap-1.5 bg-accent-red/15 px-3 py-1.5">
        <IcoOf as={AlertTriangle} className="h-3.5 w-3.5 text-accent-red" />
        <Span className="flex-1 text-[11.5px] text-accent-red">
          Diagrams draw on the web app; this is the diagram's source.
        </Span>
      </Div>
      <Div style={{ height: 280 }}>{expanded ? null : viewer}</Div>
      {expanded && (
        <Modal animationType="fade" onRequestClose={() => setExpanded(false)}>
          <SafeArea className="flex-1 bg-surface">{viewer}</SafeArea>
        </Modal>
      )}
    </Div>
  );
}
