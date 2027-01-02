import type { ReactNode } from "react";
import { useDesktop } from "@/core/hooks/useDesktop.web.ts";

export function WebOnly({ children }: { children: ReactNode }) {
  return useDesktop().isDesktop ? null : children;
}

export function DesktopOnly({ children }: { children: ReactNode }) {
  return useDesktop().isDesktop ? children : null;
}
