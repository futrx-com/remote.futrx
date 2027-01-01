import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { type ReactNode, type ComponentType } from "react";
import type {
  ProjectContainerInfo,
  ProjectMeta,
} from "@/modules/projects/models/project.ts";
import type { UsageSummary } from "@/modules/usage/models/usage.ts";

import { Settings } from "@/core/ui/web/icons.tsx";
import { ContainerStateBadge } from "@/modules/projects/ui/web/project-containers/ProjectInfoSection.tsx";
import { ProjectUsageLine } from "@/modules/projects/ui/web/project-containers/ProjectUsageLine.tsx";

// Building blocks shared by the project settings pages.

export function ProjectSettingsPanel({
  title,
  description,
  Icon,
  actions,
  allowOverflow = false,
  children,
}: {
  title: string;
  description: string;
  Icon: ComponentType<{ className?: string }>;
  /** Buttons on the title's row. */
  actions?: ReactNode;
  /** Keep menus visible when they open outside the panel. */
  allowOverflow?: boolean;
  children: ReactNode;
}) {
  return (
    <section
      className={`rounded-card border border-line bg-surface ${allowOverflow ? "" : "overflow-hidden"}`}
    >
      <header className="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div className="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint">
          <Icon className="w-4 h-4 text-ink-200" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="text-[14.5px] font-semibold text-ink-50">{title}</div>
          <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
            {description}
          </div>
        </div>
        {actions}
      </header>
      <div className="p-3 space-y-3">{children}</div>
    </section>
  );
}

export function ProjectHeader({
  project,
  info,
  refreshedAt,
  usageSummary,
  usageLoading,
  usageError,
}: {
  project: ProjectMeta;
  info?: ProjectContainerInfo;
  refreshedAt?: number;
  usageSummary: UsageSummary | null;
  usageLoading: boolean;
  usageError: string | null;
}) {
  const { formatRelativeTime } = useTimeFormat();

  return (
    <section className="rounded-card border border-line bg-surface px-4 py-3 flex items-start gap-3">
      <div className="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint">
        <Settings className="w-4 h-4 text-ink-200" />
      </div>
      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-2 min-w-0">
          <span className="text-[14.5px] font-semibold text-ink-50 truncate">
            {project.name}
          </span>
          {info && <ContainerStateBadge state={info.state ?? "UNKNOWN"} />}
        </div>
        <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug font-mono truncate">
          {project.containerName || project.slug}
        </div>
        <ProjectUsageLine
          summary={usageSummary}
          loading={usageLoading}
          error={usageError}
        />
      </div>
      {refreshedAt && (
        <div className="text-[11px] text-ink-400 mt-1.5">
          refreshed {formatRelativeTime(refreshedAt)}
        </div>
      )}
    </section>
  );
}
