import type { EmailProviderChoice } from "@/modules/email/models/smtpSettingsForm.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function EmailProviderSelector({
  providerId,
  onSelect,
}: {
  providerId: EmailProviderChoice;
  onSelect: (id: EmailProviderChoice) => void;
}) {
  return (
    <Div className="flex gap-2">
      <Button
        accessibilityState={{ selected: providerId === "gmail" }}
        onClick={() => onSelect("gmail")}
        className={`flex-1 items-start rounded-md border px-3 py-2 text-left text-xs ${
          providerId === "gmail"
            ? "border-accent-blue bg-tint text-ink-100"
            : "border-line text-ink-300"
        }`}
      >
        <Div className="flex flex-wrap items-center gap-1.5">
          <Span className="font-medium">Gmail</Span>
          <Div className="inline-flex items-center gap-0.5 text-[10px] text-accent-green">
            <Ico name="Check" className="h-3 w-3" />
            <Span>Recommended</Span>
          </Div>
        </Div>
        <Span className="mt-0.5 text-[11px] text-ink-300">
          Send through your Google account.
        </Span>
      </Button>
      <Button
        accessibilityState={{ selected: providerId === "custom" }}
        onClick={() => onSelect("custom")}
        className={`flex-1 items-start rounded-md border px-3 py-2 text-left text-xs ${
          providerId === "custom"
            ? "border-accent-blue bg-tint text-ink-100"
            : "border-line text-ink-300"
        }`}
      >
        <Span className="font-medium">Custom SMTP</Span>
        <Span className="mt-0.5 text-[11px] text-ink-300">
          Any STARTTLS, implicit TLS, or relay server.
        </Span>
      </Button>
    </Div>
  );
}
