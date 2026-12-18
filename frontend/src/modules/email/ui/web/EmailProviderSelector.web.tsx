import type { EmailProviderChoice } from "@/modules/email/models/smtpSettingsForm.ts";
import { Check } from "@/core/ui/web/icons.web.tsx";

export function EmailProviderSelector({
  providerId,
  onSelect,
}: {
  providerId: EmailProviderChoice;
  onSelect: (id: EmailProviderChoice) => void;
}) {
  return (
    <div className="flex gap-2">
      <button
        type="button"
        onClick={() => onSelect("gmail")}
        className={`flex-1 rounded-md border px-3 py-2 text-left text-xs ${
          providerId === "gmail"
            ? "border-accent-blue bg-tint text-ink-100"
            : "border-line text-ink-300"
        }`}
      >
        <div className="flex items-center gap-1.5 font-medium">
          Gmail
          <span className="inline-flex items-center gap-0.5 text-[10px] text-accent-green">
            <Check className="w-3 h-3" /> Recommended
          </span>
        </div>
        <div className="text-[11px] text-ink-300 mt-0.5">
          Send through your Google account.
        </div>
      </button>
      <button
        type="button"
        onClick={() => onSelect("custom")}
        className={`flex-1 rounded-md border px-3 py-2 text-left text-xs ${
          providerId === "custom"
            ? "border-accent-blue bg-tint text-ink-100"
            : "border-line text-ink-300"
        }`}
      >
        <div className="font-medium">Custom SMTP</div>
        <div className="text-[11px] text-ink-300 mt-0.5">
          Any STARTTLS, implicit TLS, or relay server.
        </div>
      </button>
    </div>
  );
}
