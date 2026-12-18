import type { SyntheticEvent } from "react";
import { useState } from "react";
import type { AccessRecord } from "@/modules/projects/models/project.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { AlertCircle } from "@/core/ui/web/icons.web.tsx";
import { Loading } from "@/modules/projects/ui/web/project-containers/ProjectContainerPrimitives.web.tsx";
import { RemoveButton } from "@/core/ui/web/RemoveButton.web.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.web.tsx";

export function ProjectSharingSection({
  record,
  onAdd,
  onRemove,
}: {
  record: AccessRecord;
  onAdd: (email: string) => Promise<void>;
  onRemove: (email: string) => Promise<void>;
}) {
  return (
    <>
      {record.error && (
        <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
          <div className="text-accent-red break-words">{record.error}</div>
        </div>
      )}
      <AddMemberForm onAdd={onAdd} />
      <MembersList
        members={record.data ?? []}
        loading={record.loading && !record.data}
        onRemove={onRemove}
      />
      <p className="text-[11.5px] text-ink-400 leading-relaxed">
        Members can use this project — terminal, chats, secrets, uploads,
        browser. To add someone here they must first appear in the global Users
        panel (Account &rarr; Users).
      </p>
    </>
  );
}

function AddMemberForm({ onAdd }: { onAdd: (email: string) => Promise<void> }) {
  const [email, setEmail] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const submit = async (event: SyntheticEvent) => {
    event.preventDefault();
    const normalizedEmail = email.trim().toLowerCase();
    if (!normalizedEmail) {
      setErr("Email is required.");
      return;
    }
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(normalizedEmail)) {
      setErr("That doesn't look like an email.");
      return;
    }
    setErr(null);
    setSubmitting(true);
    try {
      await onAdd(normalizedEmail);
      setEmail("");
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form
      onSubmit={submit}
      className="rounded-md border border-line bg-tint p-2.5 space-y-2"
    >
      <div className="grid gap-2 sm:grid-cols-[1fr_auto] items-center">
        <input
          type="email"
          value={email}
          onInput={(event) =>
            setEmail((event.target as HTMLInputElement).value)
          }
          placeholder="someone@example.com"
          spellCheck={false}
          autoComplete="off"
          className="h-9 px-2.5 rounded border border-line bg-inset text-[13px] text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50"
        />
        <button
          type="submit"
          disabled={submitting}
          className="btn btn-primary btn-sm text-[13px] font-medium disabled:opacity-50"
        >
          {submitting ? "Adding…" : "Add"}
        </button>
      </div>
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </form>
  );
}

function MembersList({
  members,
  loading,
  onRemove,
}: {
  members: string[];
  loading: boolean;
  onRemove: (email: string) => Promise<void>;
}) {
  if (loading) return <Loading text="Loading members…" />;
  if (members.length === 0)
    return <EmptyState text="No members yet." compact />;
  return (
    <div className="space-y-2">
      {members.map((member) => (
        <MemberRow
          key={member}
          email={member}
          onRemove={() => onRemove(member)}
        />
      ))}
    </div>
  );
}

function MemberRow({
  email,
  onRemove,
}: {
  email: string;
  onRemove: () => Promise<void>;
}) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const confirm = useConfirm();

  const remove = async () => {
    const confirmed = await confirm({
      title: "Remove member",
      description: "They lose access to this project immediately.",
      message: `${email} will no longer see this project or its chats.`,
      confirmLabel: "Remove member",
    });
    if (!confirmed) return;
    setBusy(true);
    setErr(null);
    try {
      await onRemove();
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="rounded-md border border-line bg-tint px-3 py-2 space-y-1">
      <div className="flex items-center gap-2 min-w-0">
        <span className="text-[12.5px] text-ink-50 truncate" title={email}>
          {email}
        </span>
        <RemoveButton
          onClick={remove}
          disabled={busy}
          label={`Remove ${email}`}
          title="Remove member"
          className="ml-auto"
        />
      </div>
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </div>
  );
}
