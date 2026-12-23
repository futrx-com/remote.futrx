import type { SVGAttributes } from "react";
import { type ReactNode } from "react";

export type SidebarDestination = {
  id: string;
  label: string;
  Icon: (props: SVGAttributes<SVGSVGElement>) => ReactNode;
  onClick: () => void;
  active: boolean;
  /** Something waiting there: a count or a release tag. */
  badge?: string;
};

/** The labelled destinations at the top of the expanded sidebar. */
export function SidebarNav({
  destinations,
}: {
  destinations: SidebarDestination[];
}) {
  return (
    <nav aria-label="Workspace navigation" className="space-y-0.5">
      {destinations.map(({ id, label, Icon, onClick, active, badge }) => (
        <button
          key={id}
          type="button"
          onClick={onClick}
          aria-current={active ? "page" : undefined}
          className="sidebar-nav-item pressable"
        >
          <Icon className="sidebar-nav-icon" aria-hidden="true" />
          <span className="min-w-0 flex-1 truncate">{label}</span>
          {badge && (
            <span className="max-w-[6rem] truncate rounded-full bg-tint-strong px-2 py-0.5 text-[11px] font-medium tabular-nums text-ink-300">
              {badge}
            </span>
          )}
        </button>
      ))}
    </nav>
  );
}
