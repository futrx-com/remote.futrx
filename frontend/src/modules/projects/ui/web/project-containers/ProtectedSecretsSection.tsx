import { useState } from "react";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { AlertCircle, Plus } from "@/core/ui/web/icons.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.tsx";
import { RemoveButton } from "@/core/ui/web/RemoveButton.tsx";
import { useProjectSettingsPresentation } from "@/modules/projects/hooks/useProjectSettingsPresentation.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
  ProtectedSecretsRecord,
} from "@/modules/projects/models/protectedSecret.ts";
import { Loading } from "@/modules/projects/ui/web/project-containers/ProjectContainerPrimitives.tsx";
import { ProtectedSecretForm } from "@/modules/projects/ui/web/project-containers/ProtectedSecretForm.tsx";

export function ProtectedSecretsSection({
  record,
  onSave,
  onDelete,
}: {
  record: ProtectedSecretsRecord;
  onSave: (key: string, input: ProtectedSecretInput) => Promise<void>;
  onDelete: (key: string) => Promise<void>;
}) {
  const [adding, setAdding] = useState(false);
  const list = record.data ?? [];
  const takenKeys = list.map((secret) => secret.key);

  return (
    <>
      {record.error && (
        <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
          <div className="text-accent-red break-words">{record.error}</div>
        </div>
      )}
      <p className="text-[12.5px] text-ink-300 leading-relaxed">
        Agents can use these without seeing the value: only through Remote, for
        one site, and only for the requests you allow. After saving, the value
        is never shown again.
      </p>
      {adding ? (
        <ProtectedSecretForm
          takenKeys={takenKeys}
          onSave={onSave}
          onClose={() => setAdding(false)}
        />
      ) : (
        <button
          type="button"
          onClick={() => setAdding(true)}
          className="btn btn-secondary btn-sm text-[13px] font-medium"
        >
          <Plus className="w-3.5 h-3.5" />
          Add protected secret
        </button>
      )}
      {list.length > 0 ? (
        <div className="space-y-2">
          {list.map((secret) => (
            <ProtectedSecretRow
              key={secret.key}
              secret={secret}
              takenKeys={takenKeys}
              onSave={onSave}
              onDelete={onDelete}
            />
          ))}
        </div>
      ) : record.data ? (
        <EmptyState text="No protected secrets yet." compact />
      ) : (
        !record.error && <Loading text="Loading protected secrets…" />
      )}
      <p className="text-[11.5px] text-ink-400 leading-relaxed">
        Chats outside a project run on the server itself and can still reach
        stored values.
      </p>
    </>
  );
}

function ProtectedSecretRow({
  secret,
  takenKeys,
  onSave,
  onDelete,
}: {
  secret: ProtectedSecret;
  takenKeys: string[];
  onSave: (key: string, input: ProtectedSecretInput) => Promise<void>;
  onDelete: (key: string) => Promise<void>;
}) {
  const { formatUnixDateTime } = useTimeFormat();
  const { allowedRequestsSummary } = useProjectSettingsPresentation();
  const confirm = useConfirm();
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const remove = async () => {
    const confirmed = await confirm({
      title: "Delete protected secret",
      description: "This action cannot be undone.",
      message: `Agents in this project will no longer be able to use ${secret.key}.`,
      confirmLabel: "Delete secret",
    });
    if (!confirmed) return;
    setBusy(true);
    setErr(null);
    try {
      await onDelete(secret.key);
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if (editing) {
    return (
      <ProtectedSecretForm
        existing={secret}
        takenKeys={takenKeys}
        onSave={onSave}
        onClose={() => setEditing(false)}
      />
    );
  }

  return (
    <div className="rounded-md border border-line bg-tint px-3 py-2 space-y-1">
      <div className="flex items-center gap-2 min-w-0">
        <span className="font-mono text-[12.5px] text-ink-50 truncate">
          {secret.key}
        </span>
        <span
          className="text-[11px] text-ink-400 ml-auto whitespace-nowrap"
          title={secret.updatedBy && `Updated by ${secret.updatedBy}`}
        >
          updated {formatUnixDateTime(secret.updatedAt)}
        </span>
      </div>
      <div className="flex items-center gap-2">
        <div className="flex-1 min-w-0">
          <div className="font-mono text-[12.5px] text-ink-100 break-all">
            {secret.baseUrl}
          </div>
          <div
            className="text-[12px] text-ink-300 break-words"
            title={secret.rules.join("\n")}
          >
            Allowed: {allowedRequestsSummary(secret.rules)}
            {secret.outsideRuns && " · also for terminals and services"}
          </div>
        </div>
        <button
          type="button"
          onClick={() => {
            setErr(null);
            setEditing(true);
          }}
          disabled={busy}
          aria-label={`Edit ${secret.key}`}
          className="h-7 px-2 rounded text-[11px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong"
        >
          edit
        </button>
        <RemoveButton
          onClick={() => void remove()}
          disabled={busy}
          label={`Delete ${secret.key}`}
          title="Delete"
        />
      </div>
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </div>
  );
}
