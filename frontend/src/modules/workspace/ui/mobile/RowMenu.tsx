import { useRef, useState } from "react";
import { Modal, Pressable, useWindowDimensions, View } from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { Glyph } from "@/core/ui/mobile/Controls";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { themeVars } from "@/styles/themeVars";
import { palette } from "@/styles/theme";

export interface RowMenuItem {
  label: string;
  icon: Glyph;
  danger?: boolean;
  badge?: string;
  separated?: boolean;
  onSelect: () => void;
}

const MENU_WIDTH = 184;

export function RowMenu({
  label,
  items,
  className,
  trigger,
  header,
  openAbove = false,
}: {
  label: string;
  items: RowMenuItem[];
  className?: string;
  trigger?: React.ReactNode;
  header?: string;
  openAbove?: boolean;
}) {
  const anchor = useRef<View>(null);
  const screen = useWindowDimensions();
  const dark = useTheme().canvas === palette.dark.canvas;
  const [position, setPosition] = useState<{
    top?: number;
    bottom?: number;
    left: number;
    width: number;
  }>();
  const close = () => setPosition(undefined);

  function open() {
    anchor.current?.measureInWindow((x, y, w, h) => {
      const rowHeight = screen.width < 768 ? 44 : 34;
      const height =
        items.length * rowHeight +
        items.filter((item) => item.separated).length * 9 +
        (header ? 32 : 0) +
        10;
      const width = trigger ? Math.max(MENU_WIDTH, w) : MENU_WIDTH;
      const below = y + h + 4 + height <= screen.height - 8;
      setPosition({
        ...(openAbove
          ? { bottom: screen.height - y + 8 }
          : { top: below ? y + h + 4 : Math.max(8, y - height - 4) }),
        left: Math.max(8, Math.min(x, screen.width - 8 - width)),
        width,
      });
    });
  }

  return (
    <>
      <Button
        ref={anchor}
        onClick={open}
        label={label}
        aria-expanded={!!position}
        className={
          trigger
            ? className
            : `grid h-7 w-7 max-md:h-11 max-md:w-11 flex-none place-items-center rounded-lg text-ink-400 hover:bg-tint-strong ${className ?? ""}`
        }
      >
        {trigger ?? <Ico name="MoreHorizontal" className="h-4 w-4" />}
      </Button>
      <Modal
        transparent
        visible={!!position}
        onRequestClose={close}
        animationType="fade"
      >
        <View style={[{ flex: 1 }, themeVars[dark ? "dark" : "light"]]}>
          <Pressable
            accessibilityLabel="Close menu"
            onPress={close}
            className="absolute inset-0"
          />
          <Div
            role="menu"
            style={position}
            className="absolute rounded-xl border border-line bg-raised p-1 shadow-pop"
          >
            {header && (
              <Span className="h-8 truncate px-2.5 text-xs leading-8 text-ink-400">
                {header}
              </Span>
            )}
            {items.map((item) => (
              <View key={item.label}>
                {item.separated && <Div className="mx-1 my-1 h-px bg-line" />}
                <Button
                  role="menuitem"
                  onClick={() => {
                    close();
                    item.onSelect();
                  }}
                  className={`flex h-[34px] w-full items-center gap-2.5 rounded-lg px-2.5 text-[13px] max-md:h-11 ${item.danger ? "text-accent-red hover:bg-accent-red/10" : "text-ink-100 hover:bg-tint-strong"}`}
                >
                  <Ico name={item.icon} className="h-3.5 w-3.5" />
                  <Span className="min-w-0 flex-1 truncate">{item.label}</Span>
                  {item.badge && (
                    <Span className="rounded-full bg-accent-blue/15 px-2 py-0.5 text-[11px] font-medium text-accent-blue">
                      {item.badge}
                    </Span>
                  )}
                </Button>
              </View>
            ))}
          </Div>
        </View>
      </Modal>
    </>
  );
}
