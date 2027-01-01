import type { SyntheticEvent } from "react";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { useProjectContainerFormat } from "@/modules/projects/hooks/useProjectContainerFormat.ts";
import { useState } from "react";
import type { ProjectSecret } from "@/modules/projects/models/project.ts";
import type { SecretsRecord } from "@/modules/projects/models/project.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { AlertCircle } from "@/core/ui/web/icons.tsx";
import { Loading } from "@/modules/projects/ui/web/project-containers/ProjectContainerPrimitives.tsx";

import { RemoveButton } from "@/core/ui/web/RemoveButton.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.tsx";

import type { SecretDraft } from "@/modules/projects/models/project.ts";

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
        <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
          <div className="text-accent-red break-words">{record.error}</div>
        </div>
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
      <p className="text-[11.5px] text-ink-400 leading-relaxed">
        Every agent and member of this project can read these. Agents get them
        as environment variables, and Remote also writes them to{" "}
        <span className="font-mono">/workspace/.env</span>. Edits to that file
        are not saved here. For an API key or token, add a secret instead.
      </p>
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

  const submit = async (event: SyntheticEvent) => {
    event.preventDefault();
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
    <form
      onSubmit={submit}
      className="rounded-md border border-line bg-tint p-2.5 space-y-2"
    >
      <div className="grid gap-2 sm:grid-cols-[1fr_2fr_auto] items-start">
        <input
          value={draft.key}
          onInput={(event) =>
            onDraftChange({ key: (event.target as HTMLInputElement).value })
          }
          placeholder="KEY"
          className="h-9 px-2.5 rounded border border-line bg-inset text-[13px] font-mono text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50"
        />
        <textarea
          value={draft.value}
          onInput={(event) =>
            onDraftChange({
              value: (event.target as HTMLTextAreaElement).value,
            })
          }
          placeholder="value (can have several lines, such as JSON)"
          rows={1}
          spellCheck={false}
          autoComplete="off"
          className="min-h-9 max-h-48 px-2.5 py-1.5 rounded border border-line bg-inset text-[13px] font-mono text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50 resize-y leading-[1.45] overflow-y-auto"
          style={{ fieldSizing: "content" } as any}
        />
        <button
          type="submit"
          disabled={submitting}
          className="btn btn-primary btn-sm text-[13px] font-medium disabled:opacity-50"
        >
          {submitting ? "Saving…" : "Add"}
        </button>
      </div>
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
      {hasDraft && !err && (
        <p className="text-[11px] text-ink-400">
          Draft preserved — switch tabs freely and return to finish.
        </p>
      )}
    </form>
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
    <div className="space-y-2">
      {list.map((secret) => (
        <SecretRow
          key={secret.key}
          secret={secret}
          onSave={onSave}
          onDelete={onDelete}
        />
      ))}
    </div>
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
    <div className="rounded-md border border-line bg-tint px-3 py-2 space-y-1">
      <div className="flex items-center gap-2 min-w-0">
        <span className="font-mono text-[12.5px] text-ink-50 truncate">
          {secret.key}
        </span>
        <span className="text-[11px] text-ink-400 ml-auto whitespace-nowrap">
          updated {formatUnixDateTime(secret.updatedAt)}
        </span>
      </div>
      {editing ? (
        <div className="flex items-start gap-2 flex-wrap">
          <textarea
            value={draft}
            onInput={(event) =>
              setDraft((event.target as HTMLTextAreaElement).value)
            }
            rows={1}
            spellCheck={false}
            className="flex-1 min-h-8 max-h-48 px-2 py-1 rounded border border-line bg-inset text-[12.5px] font-mono text-ink-50 focus:outline-none focus:border-accent-blue/50 resize-y leading-[1.45] overflow-y-auto"
            style={{ fieldSizing: "content" } as any}
          />
          <button
            type="button"
            onClick={() => setRevealed(!revealed)}
            className="h-8 px-2 rounded text-[11px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong"
          >
            {revealed ? "hide" : "show"}
          </button>
          <button
            type="button"
            onClick={save}
            disabled={busy}
            className="btn btn-primary btn-sm text-[12px] font-medium disabled:opacity-50"
          >
            Save
          </button>
          <button
            type="button"
            onClick={() => {
              setEditing(false);
              setDraft(secret.value);
              setErr(null);
            }}
            className="h-8 px-2 rounded text-[12px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong"
          >
            Cancel
          </button>
        </div>
      ) : (
        <div className="flex items-center gap-2">
          <code className="flex-1 text-[12.5px] font-mono text-ink-100 break-all min-w-0 whitespace-pre-wrap max-h-48 overflow-y-auto">
            {revealed
              ? secret.value
              : hasNewlines(secret.value)
                ? lineSummary(secret.value)
                : "•".repeat(Math.min(20, secret.value.length || 6))}
          </code>
          <button
            type="button"
            onClick={() => setRevealed(!revealed)}
            className="h-7 px-2 rounded text-[11px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong"
          >
            {revealed ? "hide" : "show"}
          </button>
          <button
            type="button"
            onClick={() => setEditing(true)}
            className="h-7 px-2 rounded text-[11px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong"
          >
            edit
          </button>
          <RemoveButton
            onClick={remove}
            disabled={busy}
            label="Delete"
            title="Delete"
          />
        </div>
      )}
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </div>
  );
}
