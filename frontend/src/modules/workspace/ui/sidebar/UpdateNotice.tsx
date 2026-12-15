import { Download } from "@/core/ui/icons.tsx";

/** The card above the account row when something can be updated. */
export function UpdateNotice({
  tag,
  applications,
  onOpen,
  compact,
}: {
  tag: string;
  applications?: boolean;
  onOpen: () => void;
  compact?: boolean;
}) {
  const title =
    applications && tag !== "1" ? "Updates available" : "Update available";
  const description = applications
    ? tag === "1"
      ? "1 application has a new version"
      : `${tag} applications have new versions`
    : `Release ${tag} is ready to install`;
  if (compact) {
    return (
      <button
        type="button"
        onClick={onOpen}
        aria-label={description}
        title={description}
        class="pressable grid size-8 flex-none place-items-center rounded-lg border border-line bg-raised text-ink-50 hover:bg-tint-strong"
      >
        <Download class="size-4" aria-hidden="true" />
      </button>
    );
  }
  return (
    <section
      aria-label={title}
      class="mx-3 mb-2 flex-none rounded-panel border border-line bg-raised p-3.5"
    >
      <div class="flex items-center gap-3">
        <span class="grid h-9 w-9 flex-none place-items-center rounded-full bg-tint-strong text-ink-50">
          <Download class="h-4 w-4" aria-hidden="true" />
        </span>
        <div class="min-w-0">
          <h2 class="truncate text-sm font-semibold text-ink-50">{title}</h2>
          <p class="text-xs leading-4 text-ink-300">{description}</p>
        </div>
      </div>
      <button
        type="button"
        onClick={onOpen}
        class="pressable mt-3 h-9 w-full rounded-full bg-accent-blue text-[13px] font-semibold text-on-accent hover:brightness-110 max-md:h-11"
      >
        {applications ? "Review updates" : "Update now"}
      </button>
    </section>
  );
}
