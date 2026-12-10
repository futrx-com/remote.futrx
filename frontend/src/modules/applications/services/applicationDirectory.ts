import type {
  ApplicationDirectoryCard,
  ApplicationDirectoryEntry,
  AppApplication,
  AppInstance,
  AppPackage,
  AppScope,
  MarketplaceListing,
} from "@/modules/applications/models/application.ts";

export function applicationDirectory(
  scope: AppScope,
  catalog: AppApplication[],
  instances: AppInstance[],
  packages: AppPackage[],
  releases: MarketplaceListing[],
): ApplicationDirectoryCard[] {
  const entries = new Map<string, ApplicationDirectoryEntry>();
  function entry(id: string) {
    const existing = entries.get(id);
    if (existing) return existing;
    const created: ApplicationDirectoryEntry = { id, instances: [] };
    entries.set(id, created);
    return created;
  }
  for (const app of catalog) {
    if (scope === "global" || app.scopes.includes(scope))
      entry(app.id).application = app;
  }
  for (const copy of instances) entry(copy.applicationId).instances.push(copy);
  if (scope === "global") {
    for (const pkg of packages) entry(pkg.id).pkg = pkg;
    for (const release of releases) entry(release.id).release = release;
  }

  return [...entries.values()]
    .map((item) => {
      const { application, instances, pkg, release } = item;
      const server = scope === "global";
      const localVersion =
        application?.version || pkg?.version || release?.localVersion;
      return {
        ...item,
        name:
          application?.name ||
          pkg?.name ||
          release?.name ||
          instances[0]?.name ||
          item.id,
        version: server
          ? localVersion || instances[0]?.applicationVersion
          : instances[0]?.applicationVersion,
        installed:
          instances.length > 0 ||
          (server &&
            !!(
              pkg ||
              application ||
              release?.localVersion ||
              release?.installed
            )),
        listed: server ? !!release : !!application,
      };
    })
    .sort((a, b) => a.name.localeCompare(b.name));
}
