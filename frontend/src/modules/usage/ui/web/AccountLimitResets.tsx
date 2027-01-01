import { ExternalLink, RotateCcw } from "@/core/ui/web/icons.tsx";
import type { LimitResetGuide } from "@/core/models/auth.ts";
import { useAccountLimitResets } from "@/modules/usage/hooks/useAccountLimitResets.ts";

/** The limit resets saved up on one account's plan, with a button to use one.
 *  A provider whose resets are used on its own site or app gets a link there,
 *  and any other provider nothing. */
export function AccountLimitResets({
  provider,
  accountId,
  name,
  guide,
}: {
  provider: string;
  accountId: string;
  name: string;
  guide?: LimitResetGuide;
}) {
  const resets = useAccountLimitResets({
    provider,
    accountId,
    name,
    guide,
  });
  if (!resets) return guide?.url ? <ResetsElsewhere guide={guide} /> : null;

  return (
    <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-line pt-3">
      <RotateCcw
        className={`h-3.5 w-3.5 flex-none ${resets.available ? "text-accent-blue" : "text-ink-400"}`}
        aria-hidden="true"
      />
      <span
        role="status"
        className={`min-w-0 flex-1 text-[12px] ${resets.available ? "text-ink-200" : "text-ink-400"}`}
      >
        {resets.used && "Limits reset. "}
        {resets.summary}
      </span>
      {resets.available && (
        <button
          type="button"
          onClick={resets.useNext}
          aria-label={`Use a limit reset on ${name}`}
          className="h-8 rounded bg-tint-strong px-2.5 text-[12px] font-medium text-ink-100 hover:bg-tint-active disabled:opacity-50"
        >
          Use reset
        </button>
      )}
    </div>
  );
}

function ResetsElsewhere({ guide }: { guide: LimitResetGuide }) {
  return (
    <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-line pt-3">
      <RotateCcw
        className="h-3.5 w-3.5 flex-none text-ink-400"
        aria-hidden="true"
      />
      <span className="min-w-0 flex-1 text-[12px] text-ink-400">
        {guide.note}
      </span>
      <a
        href={guide.url}
        target="_blank"
        rel="noreferrer"
        className="inline-flex items-center gap-1.5 text-[12px] font-medium text-accent-blue hover:underline"
      >
        <ExternalLink className="h-3.5 w-3.5" /> {guide.label}
      </a>
    </div>
  );
}
