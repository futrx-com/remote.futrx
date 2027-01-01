import { View } from "react-native";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import type { ReactNode } from "react";
import type {
  ProjectContainerInfo,
  ProjectMeta,
} from "@/modules/projects/models/project.ts";
import type { UsageSummary } from "@/modules/usage/models/usage.ts";

import { Settings } from "@/core/ui/mobile/icons.tsx";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf, type IconComponent } from "@/core/ui/mobile/Ico";
import { ContainerStateBadge } from "@/modules/projects/ui/mobile/project-containers/ProjectInfoSection.tsx";
import { ProjectUsageLine } from "@/modules/projects/ui/mobile/project-containers/ProjectUsageLine.tsx";

// Building blocks shared by the project settings pages.

export function ProjectSettingsPanel({
  title,
  description,
  Icon,
  actions,
  children,
}: {
  title: string;
  description: string;
  Icon: IconComponent;
  /** Buttons on the title's row. */
  actions?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line px-4 py-3">
        <Div className="mt-0.5 h-8 w-8 flex-none items-center justify-center rounded-control bg-tint">
          <IcoOf as={Icon} className="h-4 w-4 text-ink-200" />
        </Div>
        <View className="min-w-0 flex-1">
          <Span
            accessibilityRole="header"
            className="text-[14.5px] font-semibold text-ink-50"
          >
            {title}
          </Span>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            {description}
          </Span>
        </View>
        {actions}
      </Div>
      <Div className="gap-3 p-3">{children}</Div>
    </Div>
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
    <Div className="flex items-start gap-3 rounded-card border border-line bg-surface px-4 py-3">
      <Div className="mt-0.5 h-8 w-8 flex-none items-center justify-center rounded-control bg-tint">
        <IcoOf as={Settings} className="h-4 w-4 text-ink-200" />
      </Div>
      <Div className="min-w-0 flex-1">
        <Div className="flex min-w-0 items-center gap-2">
          <Span className="truncate text-[14.5px] font-semibold text-ink-50">
            {project.name}
          </Span>
          {info && <ContainerStateBadge state={info.state ?? "UNKNOWN"} />}
        </Div>
        <Span className="mt-0.5 truncate font-mono text-[12.5px] leading-snug text-ink-300">
          {project.containerName || project.slug}
        </Span>
        <ProjectUsageLine
          summary={usageSummary}
          loading={usageLoading}
          error={usageError}
        />
        {!!refreshedAt && (
          <Span className="mt-1.5 text-[11px] text-ink-400">
            refreshed {formatRelativeTime(refreshedAt)}
          </Span>
        )}
      </Div>
    </Div>
  );
}
