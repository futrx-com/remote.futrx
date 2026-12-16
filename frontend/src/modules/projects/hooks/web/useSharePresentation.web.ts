import { useMemo } from "preact/hooks";
import type {
  ContainerApp,
  ProjectShare,
  SharesRecord,
} from "@/modules/projects/models/project.ts";
import { projectShareService } from "@/modules/projects/services/web/projectShareService.web.ts";

export function useSharePortRows(
  apps: ContainerApp[] | undefined,
  shares: ProjectShare[],
) {
  return useMemo(
    () => projectShareService.portRows(apps ?? [], shares),
    [apps, shares],
  );
}

export function useActiveShares(shares: ProjectShare[]) {
  const now = Date.now();
  return projectShareService.live(shares, now).map((share) => ({
    share,
    expiry: projectShareService.formatExpiry(share.expiresAt, now),
  }));
}

export function useSharesDescription(record: SharesRecord): string {
  if (record.loading && !record.data) return "Loading public preview links…";
  if (record.error) return "Public preview links could not be loaded.";
  return projectShareService.describeCount(
    projectShareService.live(record.data ?? [], Date.now()).length,
  );
}
