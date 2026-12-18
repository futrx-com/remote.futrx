import { Download, X } from "@/core/ui/web/icons.web.tsx";

/** The card above the account row when something can be updated. */
export function UpdateNotice({
  tag,
  applications,
  onOpen,
  onDismiss,
}: {
  tag: string;
  applications?: boolean;
  onOpen: () => void;
  onDismiss: () => void;
}) {
  const title =
    applications && tag !== "1" ? "Updates available" : "Update available";
  const description = applications
    ? tag === "1"
      ? "1 application has a new version"
      : `${tag} applications have new versions`
    : `Release ${tag} is ready to install`;
  return (
    <section
      aria-label={title}
      className="relative mx-3 mb-2 flex-none rounded-panel border border-line bg-raised p-3.5 [@media(max-height:640px)]:hidden"
    >
      <div className="flex items-center gap-3">
        <span className="grid h-9 w-9 flex-none place-items-center rounded-full bg-tint-strong text-ink-50">
          <Download className="h-4 w-4" aria-hidden="true" />
        </span>
        <div className="min-w-0">
          <h2 className="truncate pe-5 text-sm font-semibold text-ink-50">
            {title}
          </h2>
          <p className="text-xs leading-4 text-ink-300">{description}</p>
        </div>
      </div>
      <button
        type="button"
        onClick={onDismiss}
        aria-label="Dismiss"
        title="Dismiss"
        className="pressable absolute end-1.5 top-1.5 grid h-7 w-7 place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50 max-md:end-0 max-md:top-0 max-md:h-11 max-md:w-11"
      >
        <X className="h-3.5 w-3.5" aria-hidden="true" />
      </button>
      <button
        type="button"
        onClick={onOpen}
        className="pressable mt-3 h-9 w-full rounded-full bg-accent-blue text-[13px] font-semibold text-on-accent hover:brightness-110 max-md:h-11"
      >
        {applications ? "Review updates" : "Update now"}
      </button>
    </section>
  );
}
