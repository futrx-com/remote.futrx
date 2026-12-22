import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

/** The card above the account row when something can be updated. */
export function UpdateNotice({
  coreTag,
  appCount = 0,
  onOpen,
  onDismiss,
}: {
  coreTag: string | null;
  appCount?: number;
  onOpen: () => void;
  /** A touch screen has no rail to tuck the card into, so it can be closed. */
  onDismiss?: () => void;
}) {
  const hasAppUpdates = appCount > 0;
  if (!coreTag && !hasAppUpdates) return null;

  const title = coreTag
    ? hasAppUpdates
      ? "Remote and app updates available"
      : "Remote update available"
    : appCount === 1
      ? "App update available"
      : "App updates available";
  const coreMessage = coreTag
    ? `Remote release ${coreTag} is ready to install.`
    : "";
  const appMessage = hasAppUpdates
    ? appCount === 1
      ? "1 app has a new version."
      : `${appCount} apps have new versions.`
    : "";
  const description = [coreMessage, appMessage].filter(Boolean).join(" ");
  return (
    <Div
      accessibilityLabel={title}
      className="mx-3 mb-2 rounded-panel border border-line bg-raised p-3.5"
    >
      <Div className="flex items-center gap-3">
        <Div className="grid h-9 w-9 flex-none place-items-center rounded-full bg-tint-strong">
          <Ico name="Download" className="h-4 w-4 text-ink-50" />
        </Div>
        <Div className="min-w-0 flex-1">
          <Span className="text-sm font-semibold text-ink-50">{title}</Span>
          <Span className="text-xs leading-4 text-ink-300">{description}</Span>
        </Div>
        {onDismiss && (
          <Button
            onClick={onDismiss}
            label="Dismiss"
            className="grid h-7 w-7 place-items-center rounded-lg text-ink-400"
          >
            <Ico name="X" className="h-3.5 w-3.5" />
          </Button>
        )}
      </Div>
      <Button
        onClick={onOpen}
        className="mt-3 flex h-11 items-center justify-center rounded-full bg-accent-blue text-[13px] font-semibold text-on-accent"
      >
        Review updates
      </Button>
    </Div>
  );
}
