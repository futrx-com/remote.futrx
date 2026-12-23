import { useLimitResetText } from "@/modules/chat/hooks/useLimitResetText.ts";
import { AlertCircle } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Linking } from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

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
    <Div className="flex items-start gap-2.5 rounded-card border border-line bg-tint px-3 py-2.5 text-sm text-ink-100">
      <IcoOf
        as={AlertCircle}
        className="mt-0.5 h-4 w-4 flex-none text-accent-red"
      />
      {usageLimit ? (
        <Div className="min-w-0 flex-1">
          <Span className="font-semibold">Usage limit reached</Span>
          <Span className="mt-1 text-ink-300">
            Try again at {usageLimit[1]} or add credits to continue.
          </Span>
          <Div className="mt-2 flex flex-wrap gap-x-4 gap-y-1">
            <Button
              className="rounded-sm font-medium underline"
              onClick={() =>
                void Linking.openURL("https://chatgpt.com/codex/settings/usage")
              }
            >
              <Span className="rounded-sm font-medium underline">
                Manage usage
              </Span>
            </Button>
            <Button
              className="rounded-sm text-ink-300 underline"
              onClick={() =>
                void Linking.openURL("https://chatgpt.com/explore/pro")
              }
            >
              <Span className="rounded-sm text-ink-300 underline">
                View Pro plan
              </Span>
            </Button>
          </Div>
        </Div>
      ) : (
        <Span className="min-w-0 flex-1">{text}</Span>
      )}
    </Div>
  );
}
