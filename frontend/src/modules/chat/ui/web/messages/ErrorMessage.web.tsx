import { useLimitResetText } from "@/modules/chat/hooks/useLimitResetText.ts";
import { AlertCircle } from "@/core/ui/web/icons.web.tsx";

export function ErrorMessage({ message, t }: { message: string; t?: number }) {
  const { limitResetText } = useLimitResetText();

  const nowMs = Date.now();
  // A usage-limit error names its reset in the container's UTC; show the viewer's time.
  const text = limitResetText.localize(message, { sentMs: t || nowMs, nowMs });
  const usageLimit =
    /^you['’]ve hit your usage limit\. Upgrade to Pro \(https:\/\/chatgpt\.com\/explore\/pro\), visit https:\/\/chatgpt\.com\/codex\/settings\/usage to purchase more credits or try again at (.+)\.$/iu.exec(
      text.trim(),
    );

  return (
    <div className="flex items-start gap-2.5 rounded-card border border-line bg-tint px-3 py-2.5 text-sm text-ink-100">
      <AlertCircle
        className="mt-0.5 h-4 w-4 flex-none text-accent-red"
        aria-hidden="true"
      />
      {usageLimit ? (
        <div className="min-w-0 flex-1">
          <p className="font-semibold">Usage limit reached</p>
          <p className="mt-1 text-ink-300 [overflow-wrap:anywhere]">
            Try again at {usageLimit[1]} or add credits to continue.
          </p>
          <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1">
            <a
              className="rounded-sm font-medium underline underline-offset-2"
              href="https://chatgpt.com/codex/settings/usage"
              target="_blank"
              rel="noopener noreferrer"
            >
              Manage usage
            </a>
            <a
              className="rounded-sm text-ink-300 underline underline-offset-2"
              href="https://chatgpt.com/explore/pro"
              target="_blank"
              rel="noopener noreferrer"
            >
              View Pro plan
            </a>
          </div>
        </div>
      ) : (
        <div
          className="min-w-0 flex-1 [overflow-wrap:anywhere]"
          title={text === message ? undefined : message}
        >
          {text}
        </div>
      )}
    </div>
  );
}
