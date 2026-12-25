import { useState } from "react";
import { View } from "react-native";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { AlertCircle, Plus } from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { BTN_SECONDARY } from "@/core/ui/mobile/buttonClasses.ts";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";
import { RemoveButton } from "@/core/ui/mobile/RemoveButton.tsx";
import { useProjectSettingsPresentation } from "@/modules/projects/hooks/useProjectSettingsPresentation.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
  ProtectedSecretsRecord,
} from "@/modules/projects/models/protectedSecret.ts";
import { Loading } from "@/modules/projects/ui/mobile/project-containers/ProjectContainerPrimitives.tsx";
import { ProtectedSecretForm } from "@/modules/projects/ui/mobile/project-containers/ProtectedSecretForm.tsx";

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
      {!!record.error && (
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
      <Span className="text-[12.5px] leading-relaxed text-ink-300">
        Agents can use these without seeing the value: only through Remote, for
        one site, and only for the requests you allow. After saving, the value
        is never shown again.
      </Span>
      {adding ? (
        <ProtectedSecretForm
          takenKeys={takenKeys}
          onSave={onSave}
          onClose={() => setAdding(false)}
        />
      ) : (
        <Button
          onClick={() => setAdding(true)}
          className={`${BTN_SECONDARY} h-8 gap-2 self-start px-2.5`}
        >
          <IcoOf as={Plus} className="h-3.5 w-3.5 text-ink-100" />
          <Span>Add protected secret</Span>
        </Button>
      )}
      {list.length > 0 ? (
        <Div className="gap-2">
          {list.map((secret) => (
            <ProtectedSecretRow
              key={secret.key}
              secret={secret}
              takenKeys={takenKeys}
              onSave={onSave}
              onDelete={onDelete}
            />
          ))}
        </Div>
      ) : record.data ? (
        <EmptyState text="No protected secrets yet." compact />
      ) : (
        !record.error && <Loading text="Loading protected secrets…" />
      )}
      <Span className="text-[11.5px] leading-relaxed text-ink-400">
        Chats outside a project run on the server itself and can still reach
        stored values.
      </Span>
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
    <Div className="gap-1 rounded-md border border-line bg-tint px-3 py-2">
      {/* Views, because a Div joins the texts inside it into one line. */}
      <View className="min-w-0 flex-row items-center gap-2">
        <Span className="min-w-0 flex-1 truncate font-mono text-[12.5px] text-ink-50">
          {secret.key}
        </Span>
        <Span className="text-[11px] text-ink-400">
          updated {formatUnixDateTime(secret.updatedAt)}
        </Span>
      </View>
      <Div className="flex-row items-center gap-2">
        <View className="min-w-0 flex-1">
          <Span className="font-mono text-[12.5px] text-ink-100">
            {secret.baseUrl}
          </Span>
          <Span className="text-[12px] text-ink-300">
            Allowed: {allowedRequestsSummary(secret.rules)}
            {secret.outsideRuns && " · also for terminals and services"}
          </Span>
        </View>
        <Button
          onClick={() => {
            setErr(null);
            setEditing(true);
          }}
          disabled={busy}
          label={`Edit ${secret.key}`}
          className="h-7 justify-center rounded px-2 text-[11px] text-ink-300"
        >
          edit
        </Button>
        <RemoveButton
          onClick={() => void remove()}
          disabled={busy}
          label={`Delete ${secret.key}`}
          title="Delete"
        />
      </Div>
      {!!err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
  );
}
