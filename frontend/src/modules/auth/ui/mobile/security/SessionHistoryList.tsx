import type { SessionHistoryEntry } from "@/modules/auth/models/security.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function SessionHistoryList({
  sessions,
}: {
  sessions: SessionHistoryEntry[];
}) {
  if (!sessions?.length) {
    return (
      <Span className="text-[12.5px] text-ink-400">
        No sign-ins recorded yet.
      </Span>
    );
  }
  return (
    <Div className="overflow-hidden rounded-lg border border-line bg-surface">
      <Div className="flex items-center gap-2 border-b border-line px-3.5 py-2.5">
        <Ico name="Clock" className="h-4 w-4 text-ink-300" />
        <Span className="text-[13px] font-medium text-ink-100">
          Recent sign-ins
        </Span>
      </Div>
      <Div>
        {sessions.map((entry, index) => (
          <Div
            key={entry.sid}
            className={`flex items-center justify-between gap-3 px-3.5 py-2.5 ${index > 0 ? "border-t border-line" : ""}`}
          >
            <Div className="min-w-0 flex-1">
              <Span className="truncate text-[12.5px] text-ink-200">
                {entry.method}
                {entry.ip ? ` · ${entry.ip}` : ""}
              </Span>
              <Span className="truncate text-[11.5px] text-ink-400">
                {entry.userAgent || "unknown device"}
              </Span>
            </Div>
            <Span className="flex-none text-[11.5px] text-ink-400">
              {new Date(entry.issuedAt * 1000).toLocaleString()}
            </Span>
          </Div>
        ))}
      </Div>
    </Div>
  );
}
