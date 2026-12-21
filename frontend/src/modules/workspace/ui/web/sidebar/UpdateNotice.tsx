import { Download } from "@/core/ui/web/icons.tsx";

/** The card above the account row when something can be updated. */
export function UpdateNotice({
  coreTag,
  appCount = 0,
  onOpen,
  compact,
}: {
  coreTag: string | null;
  appCount?: number;
  onOpen: () => void;
  compact?: boolean;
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
  if (compact) {
    return (
      <button
        type="button"
        onClick={onOpen}
        aria-label={description}
        title={description}
        className="pressable grid size-8 flex-none place-items-center rounded-lg border border-line bg-raised text-ink-50 hover:bg-tint-strong"
      >
        <Download className="size-4" aria-hidden="true" />
      </button>
    );
  }
  return (
    <section
      aria-label={title}
      className="mx-3 mb-2 flex-none rounded-panel border border-line bg-raised p-3.5"
    >
      <div className="flex items-center gap-3">
        <span className="grid h-9 w-9 flex-none place-items-center rounded-full bg-tint-strong text-ink-50">
          <Download className="h-4 w-4" aria-hidden="true" />
        </span>
        <div className="min-w-0">
          <h2 className="text-sm font-semibold text-ink-50">{title}</h2>
          <p className="text-xs leading-4 text-ink-300">{description}</p>
        </div>
      </div>
      <button
        type="button"
        onClick={onOpen}
        className="pressable mt-3 h-9 w-full rounded-full bg-accent-blue text-[13px] font-semibold text-on-accent hover:brightness-110 max-md:h-11"
      >
        Review updates
      </button>
    </section>
  );
}
