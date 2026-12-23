import { Section } from "@/core/ui/web/Section.tsx";
import { Boxes } from "@/core/ui/web/icons.tsx";
import { useAppUpdates } from "@/modules/applications/hooks/useAppUpdates.ts";
import { useSyncExtensions } from "@/modules/applications/hooks/useExtensions.web.ts";
import { ReleaseButton } from "./MarketplaceApplications.tsx";

export function AppUpdates() {
  const actions = useAppUpdates(useSyncExtensions());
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
          className="bg-accent-red/[0.05] px-4 py-2 text-[12px] text-accent-red"
        >
          {error}
          <button
            type="button"
            className="ms-2 text-accent-blue"
            onClick={actions.refresh}
          >
            Retry
          </button>
        </p>
      )}
      {feedback && (
        <p
          role="status"
          className="whitespace-pre-line px-4 py-2 text-xs text-ink-200"
        >
          {feedback}
        </p>
      )}
      {updates.length > 0 && (
        <div className="divide-y divide-line">
          {updates.map((app) => (
            <div
              key={app.id}
              className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
            >
              <div className="min-w-0 break-words">
                <h3 className="text-[13px] font-medium text-ink-100">
                  {app.name}
                </h3>
                {app.localVersion && (
                  <p className="mt-0.5 text-xs text-ink-300">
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
