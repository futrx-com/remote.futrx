import { type ReactNode } from "react";
import { PanelLeft } from "@/core/ui/web/icons.web.tsx";
import type { SidebarDestination } from "@/modules/workspace/ui/web/sidebar/SidebarNav.web.tsx";

/** The icons-only column a collapsed desktop sidebar shrinks to. */
export function WorkspaceNavigationRail({
  destinations,
  onExpand,
  account,
}: {
  destinations: SidebarDestination[];
  onExpand: () => void;
  account?: ReactNode;
}) {
  return (
    <nav
      aria-label="Workspace navigation"
      className="sidebar-rail absolute inset-y-0 right-0 hidden w-11 flex-col items-center gap-1 overflow-y-auto bg-sidebar pb-2 pt-3.5 md:flex"
    >
      {/* First, at the height of the header's collapse button, so the toggle
          stays on one line whichever way the sidebar is. */}
      <button
        type="button"
        aria-label="Expand sidebar"
        title="Expand sidebar"
        aria-expanded={false}
        onClick={onExpand}
        className="pressable mb-2 grid h-8 w-8 flex-none place-items-center rounded-lg text-ink-300
               hover:bg-tint-strong hover:text-ink-50"
      >
        <PanelLeft className="h-[17px] w-[17px]" aria-hidden="true" />
      </button>
      {destinations.map(({ id, label, Icon, onClick, active, badge }) => (
        <button
          key={id}
          type="button"
          aria-label={label}
          title={badge ? `${label} · ${badge} available` : label}
          aria-current={active ? "page" : undefined}
          onClick={onClick}
          className="pressable relative grid h-8 w-8 flex-none place-items-center rounded-lg text-ink-300
                 hover:bg-tint-strong hover:text-ink-50 aria-[current=page]:bg-tint-strong aria-[current=page]:text-ink-50"
        >
          <Icon className="h-[17px] w-[17px]" aria-hidden="true" />
          {badge && (
            <span
              className="absolute end-1.5 top-1.5 size-1.5 rounded-full bg-accent-blue"
              aria-hidden="true"
            />
          )}
        </button>
      ))}
      <div className="mt-auto">{account}</div>
    </nav>
  );
}
