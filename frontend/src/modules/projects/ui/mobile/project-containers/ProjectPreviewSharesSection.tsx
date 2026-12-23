import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useState } from "react";
import * as Clipboard from "expo-clipboard";
import { Alert } from "react-native";
import type {
  CreatedProjectShare,
  ProjectShare,
  SharesRecord,
} from "@/modules/projects/models/project.ts";
import {
  PROJECT_SHARE_DEFAULT_TTL_HOURS,
  PROJECT_SHARE_TTL_OPTIONS,
} from "@/modules/projects/constants/project.ts";
import { Select } from "@/core/ui/mobile/Select.tsx";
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
} from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Loading } from "@/modules/projects/ui/mobile/project-containers/ProjectContainerPrimitives.tsx";
import { IconButton } from "@/core/ui/mobile/IconButton.tsx";
import { RemoveButton } from "@/core/ui/mobile/RemoveButton.tsx";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";

const ROW =
  "gap-1 rounded-md border border-white/[0.08] bg-white/[0.03] px-3 py-2";
const SHARE_BUTTON =
  "h-8 items-center justify-center rounded bg-accent-blue/80 px-3 text-[12px] font-medium text-on-accent";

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
        <Div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5">
          <IcoOf
            as={AlertCircle}
            className="mt-0.5 h-4 w-4 flex-none text-accent-red"
          />
          <Span className="flex-1 text-[13px] text-accent-red">
            {record.error}
          </Span>
        </Div>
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
        <Div className="gap-2">
          {rows.map((row) => (
            <SharePortRow
              key={row.port}
              port={row.port}
              process={row.process}
              shareCount={row.shareCount}
              onShare={(ttlHours) => createFor(row.port, ttlHours)}
            />
          ))}
        </Div>
      )}

      <ActiveSharesList shares={shares} onRevoke={revoke} />

      <Span className="text-[11.5px] leading-relaxed text-ink-400">
        Anyone holding a link can open that one preview port until it expires or
        you revoke it — no sign-in, no invitation. Links never reach the IDE,
        the Agent Browser, another port, or this application. The link is shown
        once; the server keeps only a hash of it.
      </Span>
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
      await Clipboard.setStringAsync(share.url ?? "");
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  };

  return (
    <Div className="gap-2 rounded-md border border-accent-blue/30 bg-accent-blue/[0.08] px-3 py-2.5">
      <Div className="flex-row items-center gap-2">
        <IcoOf
          as={ExternalLink}
          className="h-4 w-4 flex-none text-accent-blue"
        />
        <Span className="min-w-0 flex-1 text-[12.5px] font-semibold text-ink-50">
          Public link for port {share.port} — copy it now
        </Span>
        <IconButton onClick={onDismiss} label="Hide link" title="Hide link">
          <IcoOf as={X} className="h-3.5 w-3.5" />
        </IconButton>
      </Div>
      <Div className="items-start gap-2">
        <Span className="font-mono text-[12px] text-ink-100">{share.url}</Span>
        <Button
          onClick={() => void copy()}
          className="h-8 flex-none flex-row items-center justify-center gap-1.5 rounded bg-accent-blue/80 px-2.5 text-[12px] font-medium text-on-accent"
        >
          {copied ? <IcoOf as={Check} className="h-3.5 w-3.5" /> : null}
          {copied ? "Copied" : "Copy"}
        </Button>
      </Div>
      <Span className="text-[11.5px] text-ink-300">
        This is the only time the link is shown. Closing this leaves the link
        active — revoke it below if it was not copied.
      </Span>
    </Div>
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
    <Div className={ROW}>
      <Div className="flex-row flex-wrap items-center gap-2">
        <Span className="font-mono text-[12.5px] text-ink-50">:{port}</Span>
        {process && (
          <Span className="truncate text-[11.5px] text-ink-400">{process}</Span>
        )}
        {shareCount > 0 && (
          <Span className="rounded border border-white/10 bg-white/[0.06] px-1.5 py-0.5 text-[11px] text-ink-300">
            {shareCount} {plural(shareCount, "link")}
          </Span>
        )}
      </Div>
      <Div className="flex-row items-center gap-2">
        <Select
          value={String(ttlHours)}
          onChange={(value) => setTtlHours(Number(value))}
          ariaLabel={`Link lifetime for port ${port}`}
          wrapperClass="flex-1"
          className="h-8 w-full rounded px-2 text-[12px]"
          options={PROJECT_SHARE_TTL_OPTIONS.map((option) => ({
            value: String(option.hours),
            label: option.label,
          }))}
        />
        <Button
          onClick={() => void share()}
          disabled={busy}
          className={SHARE_BUTTON}
        >
          {busy ? "Creating…" : "Share"}
        </Button>
      </Div>
      {err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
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
    <Div className="gap-2">
      {live.map(({ share, expiry }) => (
        <ActiveShareRow
          key={share.id}
          share={share}
          expiry={expiry}
          onRevoke={() => onRevoke(share.id)}
        />
      ))}
    </Div>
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

  const run = async () => {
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

  // Web asks with window.confirm; the native equivalent is a two-button alert.
  const revoke = () =>
    Alert.alert(`Revoke the public link for port ${share.port}?`, undefined, [
      { text: "Cancel", style: "cancel" },
      { text: "OK", onPress: () => void run() },
    ]);

  return (
    <Div className={ROW}>
      <Div className="min-w-0 flex-row items-center gap-2">
        <Span className="font-mono text-[12.5px] text-ink-50">
          :{share.port}
        </Span>
        {share.label && (
          <Span className="min-w-0 flex-1 truncate text-[12px] text-ink-200">
            {share.label}
          </Span>
        )}
        <Div className="ml-auto flex-row items-center gap-1">
          <IcoOf as={Clock} className="h-3 w-3 text-ink-400" />
          <Span className="text-[11px] text-ink-400">{expiry}</Span>
        </Div>
        <RemoveButton
          onClick={revoke}
          disabled={busy}
          label={`Revoke the public link for port ${share.port}`}
          title="Revoke link"
        />
      </Div>
      {share.createdBy && (
        <Span className="truncate text-[11px] text-ink-400">
          created by {share.createdBy}
        </Span>
      )}
      {err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
  );
}
