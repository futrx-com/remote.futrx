import { Linking } from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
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
    <Div className="mt-3 flex flex-wrap items-center gap-2 border-t border-line pt-3">
      <Ico
        name="RotateCcw"
        className={`h-3.5 w-3.5 ${resets.available ? "text-accent-blue" : "text-ink-400"}`}
      />
      <Span
        className={`min-w-0 flex-1 text-[12px] ${resets.available ? "text-ink-200" : "text-ink-400"}`}
      >
        {resets.used && "Limits reset. "}
        {resets.summary}
      </Span>
      {resets.available && (
        <Button
          onClick={resets.useNext}
          label={`Use a limit reset on ${name}`}
          className="h-8 items-center justify-center rounded bg-tint-strong px-2.5 text-[12px] font-medium text-ink-100"
        >
          Use reset
        </Button>
      )}
    </Div>
  );
}

function ResetsElsewhere({ guide }: { guide: LimitResetGuide }) {
  return (
    <Div className="mt-3 flex flex-wrap items-center gap-2 border-t border-line pt-3">
      <Ico name="RotateCcw" className="h-3.5 w-3.5 text-ink-400" />
      <Span className="min-w-0 flex-1 text-[12px] text-ink-400">
        {guide.note}
      </Span>
      <Button
        onClick={() => void Linking.openURL(guide.url!)}
        className="inline-flex items-center gap-1.5"
      >
        <Ico name="ExternalLink" className="h-3.5 w-3.5 text-accent-blue" />
        <Span className="text-[12px] font-medium text-accent-blue">
          {guide.label}
        </Span>
      </Button>
    </Div>
  );
}
