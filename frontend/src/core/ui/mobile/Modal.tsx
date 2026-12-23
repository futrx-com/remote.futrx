import type { ReactNode } from "react";
import {
  KeyboardAvoidingView,
  Modal as NativeModal,
  Platform,
  Pressable,
  ScrollView,
} from "react-native";
import { CloseButton } from "@/core/ui/mobile/CloseButton.tsx";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { palette } from "@/styles/theme";
import { themeVars } from "@/styles/themeVars";

const WIDTHS = {
  sm: 440,
  md: 480,
  lg: 860,
} as const;

/**
 * The card chrome shared by every modal dialog: backdrop, title row with a
 * close button, a body, and an optional footer. Back and backdrop presses
 * close it, and both are ignored while `busy` so an in-flight request can't be
 * abandoned from the chrome.
 */
export function Modal({
  open,
  titleId,
  title,
  subtitle,
  busy = false,
  width = "md",
  footer,
  onClose,
  children,
}: {
  open: boolean;
  titleId: string;
  title: string;
  subtitle?: string;
  /** Blocks dismissal (back, backdrop, X; Cancel wiring is the caller's). */
  busy?: boolean;
  width?: keyof typeof WIDTHS;
  /** Sit above other modals (e.g. a confirm opened from inside a form). */
  stacked?: boolean;
  footer?: ReactNode;
  onClose: () => void;
  children: ReactNode;
}) {
  const theme = useTheme();
  const close = () => {
    if (!busy) onClose();
  };

  return (
    <NativeModal
      visible={open}
      transparent
      animationType="fade"
      onRequestClose={close}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === "ios" ? "padding" : undefined}
        style={[
          { flex: 1 },
          themeVars[theme === palette.dark ? "dark" : "light"],
        ]}
        className="items-center justify-center bg-black/55 p-4"
      >
        <Pressable
          className="absolute inset-0"
          onPress={close}
          accessibilityLabel={`Dismiss ${title}`}
        />
        <Div
          accessibilityViewIsModal
          nativeID={titleId}
          className="max-h-full w-full overflow-hidden rounded-[14px] border border-line bg-raised"
          style={{ maxWidth: WIDTHS[width] }}
        >
          <Div className="flex items-start justify-between gap-4 px-5 pb-3.5 pt-[18px]">
            <Div className="min-w-0 flex-1 gap-[3px]">
              <Span
                accessibilityRole="header"
                className="text-[15px] font-semibold tracking-[-0.01em] text-ink-50"
              >
                {title}
              </Span>
              {!!subtitle && (
                <Div>
                  <Span className="text-[12.5px] text-ink-300">{subtitle}</Span>
                </Div>
              )}
            </Div>
            <CloseButton onClick={close} disabled={busy} />
          </Div>
          <ScrollView
            className="border-t border-line"
            contentContainerStyle={{ gap: 14, padding: 20 }}
            keyboardShouldPersistTaps="handled"
          >
            {children}
          </ScrollView>
          {!!footer && (
            <Div className="flex items-center justify-end gap-2 border-t border-line bg-tint px-5 py-3.5">
              {footer}
            </Div>
          )}
        </Div>
      </KeyboardAvoidingView>
    </NativeModal>
  );
}
