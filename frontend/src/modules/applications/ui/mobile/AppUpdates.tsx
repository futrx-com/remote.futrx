import { Section } from "@/core/ui/mobile/Section.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { useAppUpdates } from "@/modules/applications/hooks/useAppUpdates.ts";
import { ReleaseButton } from "./MarketplaceApplications.tsx";

/** `onApplied` refreshes the extensions the workspace has loaded. */
export function AppUpdates({
  onApplied,
}: {
  onApplied?: () => Promise<void> | void;
}) {
  const actions = useAppUpdates(onApplied);
  const { marketplace, feedback } = actions;
  if (!marketplace) return null;
  const { updates, loaded, error } = marketplace;
  return (
    <Section
      title="App updates"
      icon="Boxes"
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
        <Div
          accessibilityRole="alert"
          className="flex flex-wrap items-center gap-2 bg-accent-red/[0.05] px-4 py-2"
        >
          <Span className="text-[12px] text-accent-red">{error}</Span>
          <Button
            className="text-xs text-accent-blue"
            onClick={() => void actions.refresh?.()}
          >
            Retry
          </Button>
        </Div>
      )}
      {!!feedback && (
        <Span
          accessibilityRole="summary"
          className="px-4 py-2 text-xs text-ink-200"
        >
          {feedback}
        </Span>
      )}
      {updates.length > 0 && (
        <Div className="divide-y divide-line">
          {updates.map((app) => (
            <Div
              key={app.id}
              className="flex flex-wrap items-center justify-between gap-3 px-4 py-3"
            >
              <Div className="min-w-0 flex-1">
                <Span
                  accessibilityRole="header"
                  className="text-[13px] font-medium text-ink-100"
                >
                  {app.name}
                </Span>
                {!!app.localVersion && (
                  <Span className="mt-0.5 text-xs text-ink-300">
                    Installed version {app.localVersion}
                  </Span>
                )}
              </Div>
              <ReleaseButton release={app} actions={actions} />
            </Div>
          ))}
        </Div>
      )}
    </Section>
  );
}
