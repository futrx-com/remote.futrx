import { useState } from "react";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { AlertCircle, Lock, Plus } from "@/core/ui/web/icons.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.tsx";
import { RemoveButton } from "@/core/ui/web/RemoveButton.tsx";
import { SECRET_USAGE_EXAMPLE } from "@/modules/projects/constants/secretUsage.ts";
import { useProjectSettingsPresentation } from "@/modules/projects/hooks/useProjectSettingsPresentation.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
  ProtectedSecretsRecord,
} from "@/modules/projects/models/protectedSecret.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/web/ProjectSettingsPanels.tsx";
import { Loading } from "@/modules/projects/ui/web/project-containers/ProjectContainerPrimitives.tsx";
import { ProtectedSecretForm } from "@/modules/projects/ui/web/project-containers/ProtectedSecretForm.tsx";

/** The Secrets panel: values that agents can use but not read. */
export function ProtectedSecretsSection({
  record,
  onSave,
  onDelete,
}: {
  record: ProtectedSecretsRecord;
  onSave: (key: string, input: ProtectedSecretInput) => Promise<void>;
  onDelete: (key: string) => Promise<void>;
}) {
  const { protectedSecretsDescription } = useProjectSettingsPresentation();
  const [adding, setAdding] = useState(false);
  const list = record.data ?? [];
  const takenKeys = list.map((secret) => secret.key);

  return (
    <ProjectSettingsPanel
      title="Secrets"
      description={protectedSecretsDescription(record)}
      Icon={Lock}
      actions={
        !adding && (
          <button
            type="button"
            onClick={() => setAdding(true)}
            className="btn btn-secondary btn-sm flex-none text-[13px] font-medium"
          >
            <Plus className="w-3.5 h-3.5" />
            Add secret
          </button>
        )
      }
    >
      {record.error && (
        <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
          <div className="text-accent-red break-words">{record.error}</div>
        </div>
      )}
      <p className="text-[12.5px] text-ink-300 leading-relaxed">
        Agents, terminals and services in this project can use a secret without
        seeing its value. Remote adds the value to their requests, only for the
        site you enter. After saving, it is never shown again.
      </p>
      {adding && (
        <ProtectedSecretForm
          takenKeys={takenKeys}
          onSave={onSave}
          onClose={() => setAdding(false)}
        />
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
        <EmptyState text="No secrets yet." compact />
      ) : (
        !record.error && <Loading text="Loading secrets…" />
      )}
      <SecretUsage />
    </ProjectSettingsPanel>
  );
}

/** Tells how to use a saved secret, and what it can't be used for. */
function SecretUsage() {
  return (
    <div className="space-y-1.5 text-[11.5px] text-ink-400 leading-relaxed">
      <h3 className="font-medium text-ink-200">How to use a secret</h3>
      <ul className="list-disc space-y-1 pl-4">
        <li>
          <span className="text-ink-300">With an agent:</span> ask for what you
          need. The agent knows the name and site of each secret. Never paste
          the key into the chat.
        </li>
        <li>
          <span className="text-ink-300">In a script or service:</span> send the
          request to the secret&apos;s address instead of the site. For a secret
          named <code className="font-mono">API_KEY</code>:
          <code className="mt-1 block overflow-x-auto whitespace-pre rounded border border-line bg-inset px-2.5 py-1.5 font-mono text-ink-200">
            {SECRET_USAGE_EXAMPLE}
          </code>
        </li>
      </ul>
      <p>
        This works for websites and web APIs. SSH keys and database logins
        can&apos;t be used this way. Chats outside a project run on the server
        itself and can still reach stored values.
      </p>
    </div>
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
  const confirm = useConfirm();
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const remove = async () => {
    const confirmed = await confirm({
      title: "Delete secret",
      description: "This action cannot be undone.",
      message: `Nothing in this project will be able to use ${secret.key} anymore.`,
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
        <div className="flex-1 min-w-0 font-mono text-[12.5px] text-ink-100 break-all">
          {secret.baseUrl}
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
