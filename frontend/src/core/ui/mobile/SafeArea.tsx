import type { ReactNode } from "react";
import { SafeAreaView } from "react-native";

/** Pads its content clear of the device's notch, status bar and home indicator. */
export function SafeArea({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  return (
    <SafeAreaView className={className} style={{ flex: 1 }}>
      {children}
    </SafeAreaView>
  );
}
