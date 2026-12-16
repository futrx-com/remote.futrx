import { useTimeFormat } from "@/core/hooks/web/useTimeFormat.web.ts";
import type { ComponentChildren, ComponentType } from "preact";
import type {
  ProjectContainerInfo,
  ProjectMeta,
} from "@/modules/projects/models/project.ts";
import type { UsageSummary } from "@/modules/usage/models/web/usage.web.ts";

import { Settings } from "@/core/ui/web/icons.web.tsx";
import { ContainerStateBadge } from "@/modules/projects/ui/web/project-containers/ProjectInfoSection.web.tsx";
import { ProjectUsageLine } from "@/modules/projects/ui/web/project-containers/ProjectUsageLine.web.tsx";

// Building blocks shared by the project settings pages.

export function ProjectSettingsPanel({
  title,
  description,
  Icon,
  children,
}: {
  title: string;
  description: string;
  Icon: ComponentType<{ class?: string }>;
  children: ComponentChildren;
}) {
  return (
    <section class="rounded-card border border-line bg-surface overflow-hidden">
      <header class="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div class="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint">
          <Icon class="w-4 h-4 text-ink-200" />
        </div>
        <div class="flex-1 min-w-0">
          <div class="text-[14.5px] font-semibold text-ink-50">{title}</div>
          <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
            {description}
          </div>
        </div>
      </header>
      <div class="p-3 space-y-3">{children}</div>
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
    <section class="rounded-card border border-line bg-surface px-4 py-3 flex items-start gap-3">
      <div class="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint">
        <Settings class="w-4 h-4 text-ink-200" />
      </div>
      <div class="flex-1 min-w-0">
        <div class="flex items-center gap-2 min-w-0">
          <span class="text-[14.5px] font-semibold text-ink-50 truncate">
            {project.name}
          </span>
          {info && <ContainerStateBadge state={info.state ?? "UNKNOWN"} />}
        </div>
        <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug font-mono truncate">
          {project.containerName || project.slug}
        </div>
        <ProjectUsageLine
          summary={usageSummary}
          loading={usageLoading}
          error={usageError}
        />
      </div>
      {refreshedAt && (
        <div class="text-[11px] text-ink-400 mt-1.5">
          refreshed {formatRelativeTime(refreshedAt)}
        </div>
      )}
    </section>
  );
}
