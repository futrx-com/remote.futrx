import type { ComponentChildren } from "preact";
import { useEffect, useState } from "preact/hooks";
import { Check, Copy } from "@/core/ui/web/icons.web.tsx";

export function CopyButton({
  text,
  html,
  icon,
  label,
  class: className = "",
}: {
  text: () => string;
  html?: () => string;
  icon?: ComponentChildren;
  label: string;
  class?: string;
}) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 1600);
    return () => window.clearTimeout(timer);
  }, [copied]);

  async function copy() {
    const clipboard = navigator.clipboard;
    if (!clipboard) return;
    const plain = text();
    if (html && typeof ClipboardItem !== "undefined" && clipboard.write) {
      try {
        await clipboard.write([
          new ClipboardItem({
            "text/html": new Blob([html()], { type: "text/html" }),
            "text/plain": new Blob([plain], { type: "text/plain" }),
          }),
        ]);
        setCopied(true);
        return;
      } catch {
        // Keep copying available when rich clipboard writes are blocked.
      }
    }
    await clipboard.writeText(plain).then(
      () => setCopied(true),
      () => {},
    );
  }

  return (
    <button
      type="button"
      onClick={() => void copy()}
      class={`pressable grid h-7 w-7 flex-none place-items-center rounded-lg text-ink-400 hover:bg-tint-strong hover:text-ink-50 ${className}`}
      aria-label={copied ? "Copied" : label}
      title={copied ? "Copied" : label}
    >
      {copied ? (
        <Check class="h-3.5 w-3.5 text-accent-green" />
      ) : (
        (icon ?? <Copy class="h-3.5 w-3.5" />)
      )}
    </button>
  );
}
