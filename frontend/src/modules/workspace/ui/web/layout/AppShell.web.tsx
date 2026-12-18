import { type ReactNode } from "react";

export function AppShell({
  sidebar,
  children,
}: {
  sidebar: ReactNode;
  children: ReactNode;
}) {
  return (
    <div className="codex-app app-shell flex bg-app text-ink-100 overflow-hidden md:bg-sidebar">
      {sidebar}
      <main className="codex-main relative flex-1 flex flex-col min-w-0 h-full overflow-hidden bg-canvas">
        {children}
      </main>
    </div>
  );
}
