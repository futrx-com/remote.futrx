import { useState } from "react";
import { Platform } from "react-native";
import { useMobileRemote } from "@/core/hooks/useMobileRemote.mobile";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { AuditEntry, AuditFilters } from "@/modules/audit/models/audit.ts";

const fields = [
  ["project", "Project"],
  ["actor", "Actor"],
  ["action", "Action"],
  ["from", "From"],
  ["to", "To"],
] as const;
const action =
  "flex min-h-9 items-center gap-1.5 rounded-md border border-line px-2.5 text-xs text-ink-200";

export function AuditLogSettings({
  entries,
  filters,
  loading,
  loadingMore,
  hasMore,
  error,
  exportUrl,
  onFiltersChange,
  onRefresh,
  onLoadMore,
}: {
  entries: AuditEntry[];
  filters: AuditFilters;
  loading: boolean;
  loadingMore: boolean;
  hasMore: boolean;
  error: string | null;
  exportUrl: string;
  onFiltersChange: (filters: AuditFilters) => void;
  onRefresh: () => Promise<void>;
  onLoadMore: () => Promise<void>;
}) {
  const { endpoint, origin } = useMobileRemote();
  const [draft, setDraft] = useState<AuditFilters>(filters);
  const [expanded, setExpanded] = useState<number>();
  const [filterError, setFilterError] = useState("");
  function update(next: AuditFilters) {
    setExpanded(undefined);
    onFiltersChange(next);
  }

  return (
    <Div className="overflow-hidden rounded-card border border-line-strong bg-surface">
      <Div className="flex items-start gap-3 border-b border-line bg-tint px-4 py-3">
        <Div className="grid h-8 w-8 place-items-center rounded-control bg-tint-strong text-ink-200">
          <Ico name="Activity" className="h-4 w-4" />
        </Div>
        <Div className="min-w-0 flex-1">
          <Div className="flex flex-wrap items-center gap-2">
            <Span
              accessibilityRole="header"
              className="text-[14.5px] font-semibold text-ink-50"
            >
              Activity log
            </Span>
            <Span className="rounded-full border border-line bg-inset px-2 py-0.5 text-[11px] tabular-nums text-ink-300">
              {entries.length} loaded
            </Span>
          </Div>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            Who signed in, changed projects, read secrets, ran agents, and
            changed settings.
          </Span>
        </Div>
        <Button
          label="Refresh audit log"
          onClick={() => void onRefresh()}
          disabled={loading}
          className={action}
        >
          <Ico name="RotateCcw" className="h-3.5 w-3.5" />
        </Button>
      </Div>
      <Div className="gap-4 p-4">
        <Div className="gap-2">
          {fields.map(([id, label]) => (
            <Div key={id} className="gap-1">
              <Span className="text-xs text-ink-300">{label}</Span>
              <Input
                value={draft[id] ?? ""}
                onChangeText={(text) =>
                  setDraft((current) => ({ ...current, [id]: text }))
                }
                placeholder={
                  id === "from" || id === "to" ? "YYYY-MM-DDThh:mm" : undefined
                }
                accessibilityLabel={label}
                autoCapitalize="none"
                autoCorrect={false}
                className="min-h-10 rounded-md border border-line-strong bg-inset text-sm text-ink-100"
                style={{ paddingHorizontal: 10 }}
              />
            </Div>
          ))}
          <Div className="flex flex-wrap gap-2">
            <Button
              className={action}
              onClick={() => {
                if (
                  [draft.from, draft.to].some(
                    (date) =>
                      date && !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(date),
                  )
                ) {
                  setFilterError("Enter dates as YYYY-MM-DDThh:mm.");
                  return;
                }
                setFilterError("");
                update(draft);
              }}
            >
              Apply filters
            </Button>
            <Button
              className={action}
              onClick={() => {
                const empty = { actor: "", action: "", from: "", to: "" };
                setDraft(empty);
                setFilterError("");
                update(empty);
              }}
            >
              Clear
            </Button>
            {Platform.OS === "web" && (
              <Button
                className={action}
                onClick={() =>
                  window.location.assign(
                    endpoint(origin(), exportUrl),
                  )
                }
              >
                <Ico name="Download" className="h-3.5 w-3.5" />
                <Span>Export</Span>
              </Button>
            )}
          </Div>
        </Div>
        {!!(filterError || error) && (
          <Div
            accessibilityRole="alert"
            className="rounded-md border border-accent-red/30 px-3 py-2 text-xs text-accent-red"
          >
            {filterError || error}
          </Div>
        )}
        <Div className="overflow-hidden rounded-lg border border-line bg-inset">
          {entries.length === 0 && (
            <Span className="p-6 text-center text-[13px] text-ink-300">
              {loading
                ? "Loading audit entries…"
                : "No audit entries match these filters."}
            </Span>
          )}
          {entries.map((entry, index) => (
            <Div
              key={`${entry.at}-${entry.action}-${index}`}
              className="border-b border-line"
            >
              <Button
                className="flex min-h-11 items-center gap-2 px-3 py-2"
                accessibilityState={{ expanded: expanded === index }}
                onClick={() =>
                  setExpanded(expanded === index ? undefined : index)
                }
              >
                <Ico
                  name={entry.ok ? "Check" : "AlertCircle"}
                  className={`h-3.5 w-3.5 ${entry.ok ? "text-accent-green" : "text-accent-red"}`}
                />
                <Div className="min-w-0 flex-1">
                  <Span className="font-mono text-[12.5px] text-ink-100">
                    {entry.action}
                  </Span>
                  <Span className="text-xs text-ink-400">
                    {[
                      entry.actor.email || entry.actor.sub,
                      new Date(entry.at).toLocaleString(),
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </Span>
                </Div>
                <Ico
                  name={expanded === index ? "ChevronDown" : "ChevronRight"}
                  className="h-3.5 w-3.5 text-ink-400"
                />
              </Button>
              {expanded === index && (
                <Div className="gap-1.5 px-3 pb-3 text-xs text-ink-300">
                  {entry.target && (
                    <Span>
                      {[entry.target.type, entry.target.name || entry.target.id]
                        .filter(Boolean)
                        .join(" · ")}
                    </Span>
                  )}
                  {!!entry.ip && <Span>{entry.ip}</Span>}
                  {!!entry.error && (
                    <Span className="text-accent-red">{entry.error}</Span>
                  )}
                  {!!entry.meta && (
                    <Span className="font-mono">
                      {JSON.stringify(entry.meta, null, 2)}
                    </Span>
                  )}
                </Div>
              )}
            </Div>
          ))}
        </Div>
        {hasMore && (
          <Button
            onClick={() => void onLoadMore()}
            disabled={loadingMore}
            className={`${action} self-center`}
          >
            {loadingMore ? "Loading older entries…" : "Load older entries"}
          </Button>
        )}
      </Div>
    </Div>
  );
}
