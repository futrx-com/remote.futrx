import type { MouseEvent, ReactNode } from "react";

import { go } from "#core/state/router.ts";

interface LinkProps {
  to: string;
  children: ReactNode;
  className?: string;
  current?: boolean;
}

// Opens a screen inside the app. Opening it in a new tab still works.
export function Link({ to, children, className, current }: LinkProps) {
  function open(event: MouseEvent<HTMLAnchorElement>) {
    if (!event.metaKey && !event.ctrlKey && !event.shiftKey && event.button === 0) {
      event.preventDefault();
      go(to);
    }
  }
  return (
    <a href={to} className={className} aria-current={current ? "page" : undefined} onClick={open}>
      {children}
    </a>
  );
}
