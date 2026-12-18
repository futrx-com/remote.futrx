import type { SyntheticEvent } from "react";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { useState } from "react";
import { type ReactNode } from "react";
import type { AuditEntry, AuditFilters } from "@/modules/audit/models/audit.ts";
import {
  AlertCircle,
  Check,
  Download,
  Loader,
  RotateCcw,
  X,
} from "@/core/ui/web/icons.web.tsx";

// AuditLogSettings is the admin read view over the append-only trail. It is
// presentational: filtering and paging happen on the server, so this component
// only edits a filter draft, applies it, and renders whatever page arrived.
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
  return (
    <div className="space-y-4">
      <section className="rounded-card border border-line bg-surface overflow-hidden">
        <header className="px-5 py-4 flex flex-wrap items-start gap-3 border-b border-line">
          <div className="flex-1 min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-[15px] font-semibold text-ink-50">
                Activity log
              </h2>
              <span className="rounded-full border border-line bg-inset px-2 py-0.5 text-[11px] text-ink-300 tabular-nums">
                {entries.length} loaded
              </span>
            </div>
            <p className="text-[12.5px] text-ink-300 mt-1 leading-relaxed max-w-3xl">
              Who signed in, changed projects, read secrets, ran agents, and
              changed settings. Entries are append-only and kept for the
              configured retention window.
            </p>
          </div>
          <div className="flex items-center gap-1 flex-none">
            <button
              type="button"
              onClick={() => void onRefresh()}
              aria-label="Refresh audit log"
              disabled={loading}
              className="h-10 px-2.5 rounded-md inline-flex items-center gap-2 text-[12px] text-ink-200
                   hover:text-ink-50 hover:bg-tint-strong disabled:opacity-60"
            >
              <RotateCcw
                className={`w-3.5 h-3.5 ${loading ? "animate-spin" : ""}`}
              />
              <span className="hidden sm:inline">Refresh</span>
            </button>
            <a
              href={exportUrl}
              download="audit-log.jsonl"
              aria-label="Export audit log"
              className="h-10 px-2.5 rounded-md inline-flex items-center gap-2 text-[12px] text-ink-200
                   hover:text-ink-50 hover:bg-tint-strong"
              title="Download the matching date range as JSONL"
            >
              <Download className="w-3.5 h-3.5" />
              <span className="hidden sm:inline">Export</span>
            </a>
          </div>
        </header>

        <div className="p-4 space-y-4">
          <AuditFilterBar filters={filters} onApply={onFiltersChange} />

          {error && (
            <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
              <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
              <div className="text-accent-red break-words">{error}</div>
            </div>
          )}

          {loading && entries.length === 0 ? (
            <div className="rounded-lg border border-line bg-inset px-3 py-12 flex items-center justify-center gap-2 text-[13px] text-ink-300">
              <Loader className="w-4 h-4 animate-spin" /> Loading audit entries…
            </div>
          ) : entries.length === 0 ? (
            <div className="rounded-lg border border-line bg-inset px-3 py-8 text-center text-[13px] text-ink-300">
              No audit entries match these filters.
            </div>
          ) : (
            <AuditTable entries={entries} />
          )}

          {hasMore && (
            <div className="flex justify-center">
              <button
                type="button"
                onClick={() => void onLoadMore()}
                disabled={loadingMore}
                className="h-8 px-3 rounded-md text-[12px] text-ink-300 hover:text-ink-100
                     hover:bg-tint-strong border border-line disabled:opacity-50"
              >
                {loadingMore ? "Loading older entries…" : "Load older entries"}
              </button>
            </div>
          )}
        </div>
      </section>
    </div>
  );
}

// AuditFilterBar keeps a local draft so typing a partial email or a
// half-entered date does not refetch on every keystroke.
function AuditFilterBar({
  filters,
  onApply,
}: {
  filters: AuditFilters;
  onApply: (filters: AuditFilters) => void;
}) {
  const [draft, setDraft] = useState<AuditFilters>(filters);
  const dirty =
    draft.project !== filters.project ||
    draft.actor !== filters.actor ||
    draft.action !== filters.action ||
    draft.from !== filters.from ||
    draft.to !== filters.to;
  const active = Boolean(
    filters.project ||
    filters.actor ||
    filters.action ||
    filters.from ||
    filters.to,
  );

  const update = (patch: Partial<AuditFilters>) =>
    setDraft((current) => ({ ...current, ...patch }));

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    onApply(draft);
  };

  const clear = () => {
    const cleared: AuditFilters = { actor: "", action: "", from: "", to: "" };
    setDraft(cleared);
    onApply(cleared);
  };

  return (
    <form
      onSubmit={submit}
      className="rounded-lg border border-line bg-inset/60 p-4 space-y-3"
    >
      <div className="mb-1 flex items-start justify-between gap-3">
        <div>
          <h3 className="text-[13px] font-semibold text-ink-100">
            Filter activity
          </h3>
          <p className="mt-0.5 text-[11.5px] text-ink-400">
            Narrow the log by project, person, action, or time.
          </p>
        </div>
        {active && (
          <button
            type="button"
            onClick={clear}
            className="h-10 px-2.5 rounded-md inline-flex items-center gap-1.5 text-[12px] text-ink-300
                   hover:text-ink-100 hover:bg-tint-strong"
          >
            <X className="w-3.5 h-3.5" /> Clear filters
          </button>
        )}
      </div>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        <FilterField label="Project ID">
          <input
            type="text"
            value={draft.project || ""}
            onInput={(event) =>
              update({ project: (event.target as HTMLInputElement).value })
            }
            className="h-10 w-full rounded-md border border-line bg-inset px-3 text-ink-100"
          />
        </FilterField>
        <FilterField label="Actor">
          <input
            type="text"
            value={draft.actor}
            onInput={(event) =>
              update({ actor: (event.target as HTMLInputElement).value })
            }
            placeholder="someone@example.com"
            spellCheck={false}
            autoComplete="off"
            className="h-10 w-full rounded-md border border-line bg-inset px-3 text-[12px] text-ink-100
                   placeholder-ink-400 focus:outline-none focus:border-accent-blue/60"
          />
        </FilterField>
        <FilterField label="Action">
          <input
            type="text"
            value={draft.action}
            onInput={(event) =>
              update({ action: (event.target as HTMLInputElement).value })
            }
            placeholder="project.secret."
            spellCheck={false}
            autoComplete="off"
            className="h-10 w-full rounded-md border border-line bg-inset px-3 text-[12px] text-ink-100
                   placeholder-ink-400 focus:outline-none focus:border-accent-blue/60"
          />
        </FilterField>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <FilterField label="From">
          <input
            type="datetime-local"
            value={draft.from}
            onInput={(event) =>
              update({ from: (event.target as HTMLInputElement).value })
            }
            className="h-10 w-full rounded-md border border-line bg-inset px-3 text-[12px] text-ink-100
                   focus:outline-none focus:border-accent-blue/60"
          />
        </FilterField>
        <FilterField label="To">
          <input
            type="datetime-local"
            value={draft.to}
            onInput={(event) =>
              update({ to: (event.target as HTMLInputElement).value })
            }
            className="h-10 w-full rounded-md border border-line bg-inset px-3 text-[12px] text-ink-100
                   focus:outline-none focus:border-accent-blue/60"
          />
        </FilterField>
      </div>
      <div className="flex flex-wrap items-center gap-2 pt-1">
        <button
          type="submit"
          disabled={!dirty}
          className="h-10 px-3 rounded-md bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[12px]
                 font-medium disabled:opacity-50"
        >
          Apply filters
        </button>
        <span className="ml-auto text-[11.5px] text-ink-400">
          Action matches on prefix, so <code>project.</code> selects every
          project action.
        </span>
      </div>
    </form>
  );
}

function FilterField({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <label className="block min-w-0">
      <span className="mb-1 block text-[10px] uppercase tracking-wide text-ink-300">
        {label}
      </span>
      {children}
    </label>
  );
}

function AuditTable({ entries }: { entries: AuditEntry[] }) {
  const { formatTimestampString } = useTimeFormat();

  return (
    <div className="overflow-x-auto touch-scroll border border-line rounded-lg">
      <table className="w-full min-w-[40rem] text-[12.5px] border-collapse">
        <thead className="bg-inset">
          <tr>
            <AuditHeaderCell>Time</AuditHeaderCell>
            <AuditHeaderCell>Actor</AuditHeaderCell>
            <AuditHeaderCell>Action</AuditHeaderCell>
            <AuditHeaderCell>Target</AuditHeaderCell>
            <AuditHeaderCell>IP</AuditHeaderCell>
            <AuditHeaderCell>Status</AuditHeaderCell>
          </tr>
        </thead>
        <tbody>
          {entries.map((entry) => (
            <tr
              key={auditRowKey(entry)}
              className="hover:bg-tint/60 transition-colors"
            >
              <AuditCell>
                <span
                  className="whitespace-nowrap text-ink-200"
                  title={entry.at}
                >
                  {formatTimestampString(entry.at)}
                </span>
              </AuditCell>
              <AuditCell>
                <span
                  className="text-ink-100 break-all"
                  title={entry.actor.sub ?? ""}
                >
                  {entry.actor.email || "system"}
                </span>
                {entry.actor.isAdmin && (
                  <span className="ml-1.5 inline-flex items-center h-4 px-1 rounded text-[10px] text-accent-blue bg-accent-blue/[0.14]">
                    admin
                  </span>
                )}
              </AuditCell>
              <AuditCell>
                <span className="text-ink-100 whitespace-nowrap">
                  {entry.action}
                </span>
              </AuditCell>
              <AuditCell>
                <AuditTargetCell entry={entry} />
              </AuditCell>
              <AuditCell>
                <span className="whitespace-nowrap text-ink-300">
                  {entry.ip || "—"}
                </span>
              </AuditCell>
              <AuditCell>
                <AuditStatus entry={entry} />
              </AuditCell>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function AuditHeaderCell({ children }: { children: ReactNode }) {
  return (
    <th className="text-left px-3.5 py-3 font-semibold border-b border-line text-ink-200 whitespace-nowrap">
      {children}
    </th>
  );
}

function AuditCell({ children }: { children: ReactNode }) {
  return (
    <td className="px-3.5 py-3 border-b border-line align-top">{children}</td>
  );
}

function AuditTargetCell({ entry }: { entry: AuditEntry }) {
  const label = entry.target?.name || entry.target?.id;
  if (!label) return <span className="text-ink-400">—</span>;
  return (
    <span className="text-ink-200 break-all" title={entry.target?.id ?? ""}>
      {entry.target?.type ? `${entry.target.type}: ` : ""}
      {label}
    </span>
  );
}

function AuditStatus({ entry }: { entry: AuditEntry }) {
  if (entry.ok) {
    return (
      <span className="inline-flex items-center gap-1 text-accent-green whitespace-nowrap">
        <Check className="w-3 h-3" /> ok
      </span>
    );
  }
  return (
    <span
      className="inline-flex items-center gap-1 text-accent-red"
      title={entry.error ?? ""}
    >
      <AlertCircle className="w-3 h-3 flex-none" />
      <span className="break-all">{entry.error || "failed"}</span>
    </span>
  );
}

function auditRowKey(entry: AuditEntry): string {
  return `${entry.at}|${entry.action}|${entry.actor.email ?? ""}|${entry.target?.id ?? ""}`;
}
