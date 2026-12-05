import type { ComponentChildren, ComponentType } from "preact";
import type {
  AccessRecord,
  ProjectContainerInfo,
  ProjectMeta,
  SecretsRecord,
  SharesRecord,
} from "@/modules/projects/models/project.ts";
import type { UsageSummary } from "@/modules/usage/models/usage.ts";
import { projectShareService } from "@/modules/projects/services/projectShareService.ts";
import { formatRelativeTime } from "@/core/utils/relativeTime.ts";
import { plural } from "@/core/utils/plural.ts";
import { Settings } from "@/ui/icons.tsx";
import { ContainerStateBadge } from "@/modules/projects/components/project-containers/ProjectInfoSection.tsx";
import { ProjectUsageLine } from "@/modules/projects/components/project-containers/ProjectUsageLine.tsx";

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
          <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug">{description}</div>
        </div>
      </header>
      <div class="p-3 space-y-3">{children}</div>
    </section>
  );
}

export function secretsDescription(record: SecretsRecord): string {
  if (record.loading && !record.data) return "Loading project secrets…";
  if (record.error) return "Project secrets could not be loaded.";
  const count = record.data?.length ?? 0;
  return `${count} configured ${plural(count, "secret")}`;
}

export function accessDescription(record: AccessRecord): string {
  if (record.loading && !record.data) return "Loading project members…";
  if (record.error) return "Project members could not be loaded.";
  const count = record.data?.length ?? 0;
  return `${count} project ${plural(count, "member")}`;
}

export function sharesDescription(record: SharesRecord): string {
  if (record.loading && !record.data) return "Loading public preview links…";
  if (record.error) return "Public preview links could not be loaded.";
  return projectShareService.describeCount(
    projectShareService.live(record.data ?? [], Date.now()).length,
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
  return (
    <section class="rounded-card border border-line bg-surface px-4 py-3 flex items-start gap-3">
      <div class="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint">
        <Settings class="w-4 h-4 text-ink-200" />
      </div>
      <div class="flex-1 min-w-0">
        <div class="flex items-center gap-2 min-w-0">
          <span class="text-[14.5px] font-semibold text-ink-50 truncate">{project.name}</span>
          {info && <ContainerStateBadge state={info.state ?? "UNKNOWN"} />}
        </div>
        <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug font-mono truncate">
          {project.containerName || project.slug}
        </div>
        <ProjectUsageLine summary={usageSummary} loading={usageLoading} error={usageError} />
      </div>
      {refreshedAt && (
        <div class="text-[11px] text-ink-400 mt-1.5">refreshed {formatRelativeTime(refreshedAt)}</div>
      )}
    </section>
  );
}
