import type { MarketplaceListing } from "@/modules/applications/models/application.ts";
import type { useMarketplaceActions } from "@/modules/applications/hooks/useMarketplaceActions.ts";
import { Button } from "@/core/ui/mobile/Dom";

export function ReleaseButton({
  release,
  actions,
}: {
  release: MarketplaceListing;
  actions: ReturnType<typeof useMarketplaceActions>;
}) {
  return (
    <Button
      disabled={!!actions.busy}
      onClick={() => void actions.apply(release)}
      className="flex-none rounded-control bg-accent-blue/15 px-3 py-1.5 text-xs font-medium text-accent-blue"
    >
      {actions.busy === release.id
        ? "Applying…"
        : release.update
          ? "Update to " + release.version
          : "Add to server"}
    </Button>
  );
}
