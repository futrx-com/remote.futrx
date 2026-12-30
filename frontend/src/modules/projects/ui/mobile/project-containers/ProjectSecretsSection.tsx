import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { useProjectContainerFormat } from "@/modules/projects/hooks/useProjectContainerFormat.ts";
import { useState } from "react";
import { View } from "react-native";
import type { ProjectSecret } from "@/modules/projects/models/project.ts";
import type { SecretsRecord } from "@/modules/projects/models/project.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { AlertCircle } from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Loading } from "@/modules/projects/ui/mobile/project-containers/ProjectContainerPrimitives.tsx";

import { RemoveButton } from "@/core/ui/mobile/RemoveButton.tsx";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";

import type { SecretDraft } from "@/modules/projects/models/project.ts";

const TEXT_BUTTON = "h-7 justify-center rounded px-2 text-[11px] text-ink-300";

export function ProjectSecretsSection({
  record,
  draft,
  onDraftChange,
  onSave,
  onDelete,
}: {
  record: SecretsRecord;
  /** Lifted draft state — persists when the user switches away from this tab. */
  draft: SecretDraft;
  onDraftChange: (patch: Partial<SecretDraft>) => void;
  onSave: (key: string, value: string) => Promise<void>;
  onDelete: (key: string) => Promise<void>;
}) {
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
      <SecretEditor
        draft={draft}
        onDraftChange={onDraftChange}
        onSave={onSave}
      />
      <SecretsList
        list={record.data ?? []}
        loading={record.loading && !record.data}
        onSave={onSave}
        onDelete={onDelete}
      />
      <Span className="text-[11.5px] leading-relaxed text-ink-400">
        Every agent and member of this project can read these. Agents get them
        as environment variables, and Remote also writes them to{" "}
        <Span className="font-mono text-[11.5px]">/workspace/.env</Span>. Edits
        to that file are not saved here. For an API key or token, add a secret
        instead.
      </Span>
    </>
  );
}

function SecretEditor({
  draft,
  onDraftChange,
  onSave,
}: {
  /** Lifted draft state — caller owns this so it survives tab navigation. */
  draft: SecretDraft;
  onDraftChange: (patch: Partial<SecretDraft>) => void;
  onSave: (key: string, value: string) => Promise<void>;
}) {
  const [submitting, setSubmitting] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const submit = async () => {
    const normalizedKey = draft.key.trim();
    if (!normalizedKey) {
      setErr("Key is required.");
      return;
    }
    if (!/^[A-Za-z_][A-Za-z0-9_]*$/.test(normalizedKey)) {
      setErr("Key must match [A-Za-z_][A-Za-z0-9_]*");
      return;
    }
    setErr(null);
    setSubmitting(true);
    try {
      await onSave(normalizedKey, draft.value);
      // Clear the draft on success so the form resets.
      onDraftChange({ key: "", value: "" });
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  const hasDraft = draft.key.trim() !== "" || draft.value !== "";

  return (
    <Div className="gap-2 rounded-md border border-line bg-tint p-2.5">
      <Div className="items-start gap-2">
        <Input
          value={draft.key}
          onChangeText={(key) => onDraftChange({ key })}
          placeholder="KEY"
          autoCapitalize="none"
          autoCorrect={false}
          className="h-9 w-full rounded border border-line bg-inset px-2.5 font-mono text-[13px] text-ink-50"
        />
        <Input
          value={draft.value}
          onChangeText={(value) => onDraftChange({ value })}
          placeholder="value (can have several lines, such as JSON)"
          multiline
          spellCheck={false}
          autoCapitalize="none"
          autoCorrect={false}
          className="max-h-48 min-h-9 w-full rounded border border-line bg-inset px-2.5 py-1.5 font-mono text-[13px] leading-[1.45] text-ink-50"
        />
        <Button
          onClick={() => void submit()}
          disabled={submitting}
          className={`${BTN_PRIMARY} h-8 justify-center px-2.5 text-[13px] font-medium`}
        >
          {submitting ? "Saving…" : "Add"}
        </Button>
      </Div>
      {err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
      {hasDraft && !err && (
        <Span className="text-[11px] text-ink-400">
          Draft preserved — switch tabs freely and return to finish.
        </Span>
      )}
    </Div>
  );
}

function SecretsList({
  list,
  loading,
  onSave,
  onDelete,
}: {
  list: ProjectSecret[];
  loading: boolean;
  onSave: (key: string, value: string) => Promise<void>;
  onDelete: (key: string) => Promise<void>;
}) {
  if (loading) return <Loading text="Loading variables…" />;
  if (list.length === 0) return <EmptyState text="No variables yet." compact />;
  return (
    <Div className="gap-2">
      {list.map((secret) => (
        <SecretRow
          key={secret.key}
          secret={secret}
          onSave={onSave}
          onDelete={onDelete}
        />
      ))}
    </Div>
  );
}

function SecretRow({
  secret,
  onSave,
  onDelete,
}: {
  secret: ProjectSecret;
  onSave: (key: string, value: string) => Promise<void>;
  onDelete: (key: string) => Promise<void>;
}) {
  const { formatUnixDateTime } = useTimeFormat();
  const { hasNewlines, lineSummary } = useProjectContainerFormat();

  const confirm = useConfirm();
  const [editing, setEditing] = useState(false);
  const [revealed, setRevealed] = useState(false);
  const [draft, setDraft] = useState(secret.value);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const save = async () => {
    setBusy(true);
    setErr(null);
    try {
      await onSave(secret.key, draft);
      setEditing(false);
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const remove = async () => {
    const confirmed = await confirm({
      title: "Delete variable",
      description: "This action cannot be undone.",
      message: `${secret.key} will be removed from this project's environment.`,
      confirmLabel: "Delete variable",
    });
    if (!confirmed) return;
    setBusy(true);
    try {
      await onDelete(secret.key);
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Div className="gap-1 rounded-md border border-line bg-tint px-3 py-2">
      {/* A View, because a Div joins the texts inside it into one line. */}
      <View className="min-w-0 flex-row items-center gap-2">
        <Span className="min-w-0 flex-1 truncate font-mono text-[12.5px] text-ink-50">
          {secret.key}
        </Span>
        <Span className="text-[11px] text-ink-400">
          updated {formatUnixDateTime(secret.updatedAt)}
        </Span>
      </View>
      {editing ? (
        <Div className="items-start gap-2">
          <Input
            value={draft}
            onChangeText={setDraft}
            multiline
            spellCheck={false}
            autoCapitalize="none"
            autoCorrect={false}
            className="max-h-48 min-h-8 w-full rounded border border-line bg-inset px-2 py-1 font-mono text-[12.5px] leading-[1.45] text-ink-50"
          />
          <Div className="flex-row flex-wrap items-center gap-2">
            <Button
              onClick={() => setRevealed(!revealed)}
              className={`h-8 ${TEXT_BUTTON}`}
            >
              {revealed ? "hide" : "show"}
            </Button>
            <Button
              onClick={() => void save()}
              disabled={busy}
              className={`${BTN_PRIMARY} h-8 justify-center px-2.5 text-[12px] font-medium`}
            >
              Save
            </Button>
            <Button
              onClick={() => {
                setEditing(false);
                setDraft(secret.value);
                setErr(null);
              }}
              className="h-8 justify-center rounded px-2 text-[12px] text-ink-300"
            >
              Cancel
            </Button>
          </Div>
        </Div>
      ) : (
        <Div className="flex-row items-center gap-2">
          <Span className="min-w-0 flex-1 font-mono text-[12.5px] text-ink-100">
            {revealed
              ? secret.value
              : hasNewlines(secret.value)
                ? lineSummary(secret.value)
                : "•".repeat(Math.min(20, secret.value.length || 6))}
          </Span>
          <Button
            onClick={() => setRevealed(!revealed)}
            className={TEXT_BUTTON}
          >
            {revealed ? "hide" : "show"}
          </Button>
          <Button onClick={() => setEditing(true)} className={TEXT_BUTTON}>
            edit
          </Button>
          <RemoveButton
            onClick={() => void remove()}
            disabled={busy}
            label="Delete"
            title="Delete"
          />
        </Div>
      )}
      {err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
  );
}
