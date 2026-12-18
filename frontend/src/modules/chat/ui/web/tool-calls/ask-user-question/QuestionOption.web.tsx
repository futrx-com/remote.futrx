import { Check } from "@/core/ui/web/icons.web.tsx";

export function QuestionOption({
  label,
  description,
  active,
  multi,
  onClick,
}: {
  label: string;
  description?: string;
  active: boolean;
  multi: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`text-left rounded-md border px-3 py-2.5 min-h-12 transition-colors
              ${
                active
                  ? "border-accent-blue bg-accent-blue/15"
                  : "border-line bg-tint hover:bg-tint-strong"
              }`}
    >
      <div className="flex items-start gap-2">
        <div
          className={`flex-none mt-0.5 w-4 h-4 ${multi ? "rounded-sm" : "rounded-full"}
                     border ${active ? "bg-accent-blue border-accent-blue" : "border-ink-300"}
                     grid place-items-center`}
        >
          {active && <Check className="w-3 h-3 text-on-accent" />}
        </div>
        <div className="flex-1 min-w-0">
          <div
            className={`text-[13px] font-medium ${active ? "text-accent-blue" : "text-ink-100"}`}
          >
            {label}
          </div>
          {description && (
            <div className="text-[11.5px] text-ink-300 mt-0.5 leading-snug">
              {description}
            </div>
          )}
        </div>
      </div>
    </button>
  );
}
