import { Section } from "@/core/ui/Section.tsx";
import { Boxes } from "@/core/ui/icons.tsx";
import type { MarketplaceListing } from "@/modules/applications/models/application.ts";
import {
  useAppUpdates,
  type useMarketplaceActions,
} from "@/modules/applications/hooks/useMarketplaceActions.ts";

export function ReleaseButton({
  release,
  actions,
}: {
  release: MarketplaceListing;
  actions: ReturnType<typeof useMarketplaceActions>;
}) {
  return (
    <button
      type="button"
      disabled={!!actions.busy}
      onClick={() => void actions.apply(release)}
      title={
        release.update
          ? "Update the server package and running copies. Stopped copies update on start."
          : "Make this application available on this server"
      }
      class="shrink-0 rounded-control bg-accent-blue/15 px-3 py-1.5 text-xs font-medium text-accent-blue disabled:opacity-50"
    >
      {actions.busy === release.id
        ? "Applying…"
        : release.update
          ? "Update to " + release.version
          : "Add to server"}
    </button>
  );
}

export function AppUpdates() {
  const actions = useAppUpdates();
  const { marketplace, feedback } = actions;
  if (!marketplace) return null;
  const { updates, loaded, error } = marketplace;
  return (
    <Section
      title="App updates"
      Icon={Boxes}
      description={
        error
          ? "Couldn’t check for app updates."
          : !loaded
            ? "Checking for app updates…"
            : updates.length === 0
              ? "All apps are up to date."
              : updates.length === 1
                ? "1 app has a new version."
                : `${updates.length} apps have new versions.`
      }
    >
      {error && (
        <p
          role="alert"
          class="bg-accent-red/[0.05] px-4 py-2 text-[12px] text-accent-red"
        >
          {error}
          <button
            type="button"
            class="ms-2 text-accent-blue"
            onClick={actions.refresh}
          >
            Retry
          </button>
        </p>
      )}
      {feedback && (
        <p
          role="status"
          class="whitespace-pre-line px-4 py-2 text-xs text-ink-200"
        >
          {feedback}
        </p>
      )}
      {updates.length > 0 && (
        <div class="divide-y divide-line">
          {updates.map((app) => (
            <div
              key={app.id}
              class="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
            >
              <div class="min-w-0 break-words">
                <h3 class="text-[13px] font-medium text-ink-100">{app.name}</h3>
                {app.localVersion && (
                  <p class="mt-0.5 text-xs text-ink-300">
                    Installed version {app.localVersion}
                  </p>
                )}
              </div>
              <ReleaseButton release={app} actions={actions} />
            </div>
          ))}
        </div>
      )}
    </Section>
  );
}
