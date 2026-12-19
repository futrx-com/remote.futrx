import { Div } from "@/core/ui/mobile/Dom";

/** Shown in place of an admin-managed settings page for everyone else. */
export function SettingsNotice({ children }: { children: string }) {
  return (
    <Div className="rounded-card border border-line bg-surface p-4 text-[13px] leading-relaxed text-ink-300">
      {children}
    </Div>
  );
}
