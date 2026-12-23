import { useState } from "react";
import {
  Dimensions,
  useWindowDimensions,
  type GestureResponderEvent,
} from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

/**
 * Remembers where a composer control was pressed, so the menu it opens can
 * sit above it and stay on screen.
 */
export function useMenuAnchor() {
  const t = useTheme();
  const { width } = useWindowDimensions();
  const [anchor, setAnchor] = useState({
    left: 12,
    bottom: 132,
    rightEdge: 12,
  });

  function open(event: GestureResponderEvent, show: () => void) {
    event.currentTarget.measureInWindow((x, y, triggerWidth) => {
      setAnchor({
        left: x,
        rightEdge: x + triggerWidth,
        bottom: Math.max(12, Dimensions.get("window").height - y + 8),
      });
      show();
    });
  }

  function panelStyle(kind: "skills" | "execution") {
    const isSkills = kind === "skills";
    const panelWidth = Math.min(isSkills ? 460 : 440, width - 16);
    const left = isSkills ? anchor.rightEdge - panelWidth : anchor.left;
    return {
      left: Math.max(8, Math.min(left, width - panelWidth - 8)),
      bottom: anchor.bottom,
      width: panelWidth,
      maxHeight: Math.min(
        isSkills ? 360 : 400,
        Math.max(0, Dimensions.get("window").height - anchor.bottom - 8),
      ),
      backgroundColor: t.raised,
      borderColor: t.line,
      boxShadow: t.shadow,
    };
  }

  return { anchor, open, panelStyle };
}
