import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useState } from "react";
import type {
  CreatedProjectShare,
  ProjectShare,
  SharesRecord,
} from "@/modules/projects/models/project.ts";
import {
  PROJECT_SHARE_DEFAULT_TTL_HOURS,
  PROJECT_SHARE_TTL_OPTIONS,
} from "@/modules/projects/constants/project.ts";
import { Select } from "@/core/ui/web/Select.web.tsx";
import {
  useActiveShares,
  useSharePortRows,
} from "@/modules/projects/hooks/useSharePresentation.ts";
import {
  AlertCircle,
  Check,
  Clock,
  ExternalLink,
  X,
} from "@/core/ui/web/icons.web.tsx";
import { Loading } from "@/modules/projects/ui/web/project-containers/ProjectContainerPrimitives.web.tsx";
import { IconButton } from "@/core/ui/web/IconButton.web.tsx";
import { RemoveButton } from "@/core/ui/web/RemoveButton.web.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.web.tsx";

export function ProjectPreviewSharesSection({
  record,
  onCreate,
  onRevoke,
}: {
  record: SharesRecord;
  onCreate: (
    port: number,
    ttlHours: number,
    label?: string,
  ) => Promise<CreatedProjectShare>;
  onRevoke: (shareId: string) => Promise<void>;
}) {
  // Held in the section, not the row, so switching ports does not lose the
  // link the operator has not copied yet.
  const [issued, setIssued] = useState<CreatedProjectShare | null>(null);
  const shares = record.data ?? [];
  const rows = useSharePortRows(record.apps, shares);
  const createFor = async (port: number, ttlHours: number) => {
    const created = await onCreate(port, ttlHours);
    setIssued(created);
  };

  const revoke = async (shareId: string) => {
    await onRevoke(shareId);
    setIssued((current) => (current?.id === shareId ? null : current));
  };

  return (
    <>
      {record.error && (
        <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
          <div className="text-accent-red break-words">{record.error}</div>
        </div>
      )}

      {issued?.url && (
        <IssuedLink share={issued} onDismiss={() => setIssued(null)} />
      )}

      {record.loading && !record.data ? (
        <Loading text="Loading preview ports…" />
      ) : rows.length === 0 ? (
        <EmptyState
          text="No shareable app is listening. Start the project's dev server, then refresh."
          compact
        />
      ) : (
        <div className="space-y-2">
          {rows.map((row) => (
            <SharePortRow
              key={row.port}
              port={row.port}
              process={row.process}
              shareCount={row.shareCount}
              onShare={(ttlHours) => createFor(row.port, ttlHours)}
            />
          ))}
        </div>
      )}

      <ActiveSharesList shares={shares} onRevoke={revoke} />

      <p className="text-[11.5px] text-ink-400 leading-relaxed">
        Anyone holding a link can open that one preview port until it expires or
        you revoke it — no sign-in, no invitation. Links never reach the IDE,
        the Agent Browser, another port, or this application. The link is shown
        once; the server keeps only a hash of it.
      </p>
    </>
  );
}

function IssuedLink({
  share,
  onDismiss,
}: {
  share: CreatedProjectShare;
  onDismiss: () => void;
}) {
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(share.url ?? "");
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  };

  return (
    <div className="rounded-md border border-accent-blue/30 bg-accent-blue/[0.08] px-3 py-2.5 space-y-2">
      <div className="flex items-center gap-2">
        <ExternalLink className="w-4 h-4 flex-none text-accent-blue" />
        <div className="text-[12.5px] font-semibold text-ink-50">
          Public link for port {share.port} — copy it now
        </div>
        <IconButton
          onClick={onDismiss}
          label="Hide link"
          title="Hide link"
          className="ml-auto"
        >
          <X className="w-3.5 h-3.5" />
        </IconButton>
      </div>
      <div className="flex items-start gap-2">
        <code className="flex-1 min-w-0 text-[12px] font-mono text-ink-100 break-all">
          {share.url}
        </code>
        <button
          type="button"
          onClick={copy}
          className="h-8 px-2.5 rounded bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[12px] font-medium inline-flex items-center gap-1.5 flex-none"
        >
          {copied ? <Check className="w-3.5 h-3.5" /> : null}
          {copied ? "Copied" : "Copy"}
        </button>
      </div>
      <div className="text-[11.5px] text-ink-300">
        This is the only time the link is shown. Closing this leaves the link
        active — revoke it below if it was not copied.
      </div>
    </div>
  );
}

function SharePortRow({
  port,
  process,
  shareCount,
  onShare,
}: {
  port: number;
  process?: string;
  shareCount: number;
  onShare: (ttlHours: number) => Promise<void>;
}) {
  const { plural } = useTextFormat();

  const [ttlHours, setTtlHours] = useState(PROJECT_SHARE_DEFAULT_TTL_HOURS);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const share = async () => {
    setBusy(true);
    setErr(null);
    try {
      await onShare(ttlHours);
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="rounded-md border border-white/[0.08] bg-white/[0.03] px-3 py-2 space-y-1">
      <div className="flex items-center gap-2 flex-wrap">
        <span className="font-mono text-[12.5px] text-ink-50">:{port}</span>
        {process && (
          <span className="text-[11.5px] text-ink-400 truncate">{process}</span>
        )}
        {shareCount > 0 && (
          <span className="text-[11px] text-ink-300 rounded px-1.5 py-0.5 bg-white/[0.06] border border-white/10">
            {shareCount} {plural(shareCount, "link")}
          </span>
        )}
        <div className="ml-auto flex items-center gap-2">
          <Select
            value={String(ttlHours)}
            onChange={(value) => setTtlHours(Number(value))}
            ariaLabel={`Link lifetime for port ${port}`}
            wrapperClass="w-auto"
            className="w-auto h-8 px-2 rounded text-[12px]"
            options={PROJECT_SHARE_TTL_OPTIONS.map((option) => ({
              value: String(option.hours),
              label: option.label,
            }))}
          />
          <button
            type="button"
            onClick={share}
            disabled={busy}
            className="h-8 px-3 rounded bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[12px] font-medium disabled:opacity-50"
          >
            {busy ? "Creating…" : "Share"}
          </button>
        </div>
      </div>
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </div>
  );
}

function ActiveSharesList({
  shares,
  onRevoke,
}: {
  shares: ProjectShare[];
  onRevoke: (shareId: string) => Promise<void>;
}) {
  const live = useActiveShares(shares);
  if (live.length === 0)
    return <EmptyState text="No active public links." compact />;
  return (
    <div className="space-y-2">
      {live.map(({ share, expiry }) => (
        <ActiveShareRow
          key={share.id}
          share={share}
          expiry={expiry}
          onRevoke={() => onRevoke(share.id)}
        />
      ))}
    </div>
  );
}

function ActiveShareRow({
  share,
  expiry,
  onRevoke,
}: {
  share: ProjectShare;
  expiry: string;
  onRevoke: () => Promise<void>;
}) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const revoke = async () => {
    if (!confirm(`Revoke the public link for port ${share.port}?`)) return;
    setBusy(true);
    setErr(null);
    try {
      await onRevoke();
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="rounded-md border border-white/[0.08] bg-white/[0.03] px-3 py-2 space-y-1">
      <div className="flex items-center gap-2 min-w-0">
        <span className="font-mono text-[12.5px] text-ink-50">
          :{share.port}
        </span>
        {share.label && (
          <span
            className="text-[12px] text-ink-200 truncate"
            title={share.label}
          >
            {share.label}
          </span>
        )}
        <span className="text-[11px] text-ink-400 inline-flex items-center gap-1 whitespace-nowrap ml-auto">
          <Clock className="w-3 h-3" />
          {expiry}
        </span>
        <RemoveButton
          onClick={revoke}
          disabled={busy}
          label={`Revoke the public link for port ${share.port}`}
          title="Revoke link"
        />
      </div>
      {share.createdBy && (
        <div className="text-[11px] text-ink-400 truncate">
          created by {share.createdBy}
        </div>
      )}
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </div>
  );
}
