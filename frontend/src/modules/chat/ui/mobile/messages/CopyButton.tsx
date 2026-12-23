import { type ReactNode } from "react";
import { useEffect, useState } from "react";
import * as Clipboard from "expo-clipboard";
import { Check, Copy } from "@/core/ui/mobile/icons.tsx";
import { Button } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";

export function CopyButton({
  text,
  icon,
  label,
  className = "",
}: {
  text: () => string;
  /** Web also writes a rich-text copy; native clipboards take plain text. */
  html?: () => string;
  icon?: ReactNode;
  label: string;
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 1600);
    return () => clearTimeout(timer);
  }, [copied]);

  async function copy() {
    await Clipboard.setStringAsync(text()).then(
      () => setCopied(true),
      () => {},
    );
  }

  return (
    <Button
      onClick={() => void copy()}
      className={`h-7 w-7 flex-none items-center justify-center rounded-lg text-ink-400 ${className}`}
      label={copied ? "Copied" : label}
    >
      {copied ? (
        <IcoOf as={Check} className="h-3.5 w-3.5 text-accent-green" />
      ) : (
        (icon ?? <IcoOf as={Copy} className="h-3.5 w-3.5" />)
      )}
    </Button>
  );
}
