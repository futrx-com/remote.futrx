import type { SessionHistoryEntry } from "@/modules/auth/models/security.ts";
import { Clock } from "@/core/ui/web/icons.web.tsx";

export function SessionHistoryList({
  sessions,
}: {
  sessions: SessionHistoryEntry[];
}) {
  if (!sessions?.length) {
    return (
      <div className="text-[12.5px] text-ink-400">
        No sign-ins recorded yet.
      </div>
    );
  }
  return (
    <div className="rounded-lg border border-line bg-surface overflow-hidden">
      <div className="px-3.5 py-2.5 border-b border-line flex items-center gap-2">
        <Clock className="w-4 h-4 text-ink-300" />
        <div className="text-[13px] font-medium text-ink-100">
          Recent sign-ins
        </div>
      </div>
      <ul className="divide-y divide-line">
        {sessions.map((entry) => (
          <li
            key={entry.sid}
            className="px-3.5 py-2.5 text-[12.5px] text-ink-200 flex items-center justify-between gap-3"
          >
            <div className="min-w-0">
              <div className="truncate">
                {entry.method}
                {entry.ip ? ` · ${entry.ip}` : ""}
              </div>
              <div className="text-[11.5px] text-ink-400 truncate">
                {entry.userAgent || "unknown device"}
              </div>
            </div>
            <div className="text-[11.5px] text-ink-400 flex-none">
              {new Date(entry.issuedAt * 1000).toLocaleString()}
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
