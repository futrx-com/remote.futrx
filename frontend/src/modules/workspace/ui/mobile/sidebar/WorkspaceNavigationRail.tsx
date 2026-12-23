import type { ReactNode } from "react";

/**
 * The icons-only column a collapsed desktop sidebar shrinks to. A phone's
 * sidebar is a drawer that is either open or closed, so there is no collapsed
 * state to draw and this renders nothing.
 */
export function WorkspaceNavigationRail(_props: {
  onExpand?: () => void;
  account?: ReactNode;
}) {
  return null;
}
