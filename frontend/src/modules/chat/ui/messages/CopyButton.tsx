import { useEffect, useState } from "preact/hooks";
import { Check, Copy } from "@/core/ui/icons.tsx";

export function CopyButton({
  text,
  label,
  class: className = "",
}: {
  text: () => string;
  label: string;
  class?: string;
}) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 1600);
    return () => window.clearTimeout(timer);
  }, [copied]);

  return (
    <button
      type="button"
      onClick={() => {
        void navigator.clipboard?.writeText(text()).then(
          () => setCopied(true),
          () => {},
        );
      }}
      class={`pressable grid h-7 w-7 flex-none place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50 ${className}`}
      aria-label={copied ? "Copied" : label}
      title={copied ? "Copied" : label}
    >
      {copied ? (
        <Check class="h-3.5 w-3.5 text-accent-green" />
      ) : (
        <Copy class="h-3.5 w-3.5" />
      )}
    </button>
  );
}
