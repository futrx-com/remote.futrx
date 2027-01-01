import { useState } from "react";
import { View } from "react-native";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { AlertCircle, Lock, Plus } from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { BTN_SECONDARY } from "@/core/ui/mobile/buttonClasses.ts";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";
import { RemoveButton } from "@/core/ui/mobile/RemoveButton.tsx";
import { SECRET_USAGE_EXAMPLE } from "@/modules/projects/constants/secretUsage.ts";
import { useProjectSettingsPresentation } from "@/modules/projects/hooks/useProjectSettingsPresentation.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
  ProtectedSecretsRecord,
} from "@/modules/projects/models/protectedSecret.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/mobile/ProjectSettingsPanels.tsx";
import { Loading } from "@/modules/projects/ui/mobile/project-containers/ProjectContainerPrimitives.tsx";
import { ProtectedSecretForm } from "@/modules/projects/ui/mobile/project-containers/ProtectedSecretForm.tsx";

const USAGE_TEXT = "text-[11.5px] leading-relaxed text-ink-400";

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
          <Button
            onClick={() => setAdding(true)}
            className={`${BTN_SECONDARY} h-8 flex-none gap-2 px-2.5`}
          >
            <IcoOf as={Plus} className="h-3.5 w-3.5 text-ink-100" />
            <Span>Add secret</Span>
          </Button>
        )
      }
    >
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
        Agents, terminals and services in this project can use a secret without
        seeing its value. Remote adds the value to their requests, only for the
        site you enter. After saving, it is never shown again.
      </Span>
      {adding && (
        <ProtectedSecretForm
          takenKeys={takenKeys}
          onSave={onSave}
          onClose={() => setAdding(false)}
        />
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
    <View className="gap-1.5">
      <Span
        accessibilityRole="header"
        className="text-[11.5px] font-medium text-ink-200"
      >
        How to use a secret
      </Span>
      <Span className={USAGE_TEXT}>
        <Span className="text-[11.5px] text-ink-300">With an agent:</Span> ask
        for what you need. The agent knows the name and site of each secret.
        Never paste the key into the chat.
      </Span>
      <Span className={USAGE_TEXT}>
        <Span className="text-[11.5px] text-ink-300">
          In a script or service:
        </Span>{" "}
        send the request to the secret&apos;s address instead of the site. For a
        secret named{" "}
        <Span className="font-mono text-[11.5px] text-ink-400">API_KEY</Span>:
      </Span>
      <View className="rounded border border-line bg-inset px-2.5 py-1.5">
        <Span className="font-mono text-[11.5px] text-ink-200">
          {SECRET_USAGE_EXAMPLE}
        </Span>
      </View>
      <Span className={USAGE_TEXT}>
        This works for websites and web APIs. SSH keys and database logins
        can&apos;t be used this way. Chats outside a project run on the server
        itself and can still reach stored values.
      </Span>
    </View>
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
        <Span className="min-w-0 flex-1 font-mono text-[12.5px] text-ink-100">
          {secret.baseUrl}
        </Span>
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
