import type { MarketplaceListing } from "@/modules/applications/models/application.ts";
import type { useMarketplaceActions } from "@/modules/applications/hooks/web/useMarketplaceActions.web.ts";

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
