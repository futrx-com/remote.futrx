import { useState } from "react";
import type { AccessRecord } from "@/modules/projects/models/project.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { AlertCircle } from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Loading } from "@/modules/projects/ui/mobile/project-containers/ProjectContainerPrimitives.tsx";
import { RemoveButton } from "@/core/ui/mobile/RemoveButton.tsx";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";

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
      <AddMemberForm onAdd={onAdd} />
      <MembersList
        members={record.data ?? []}
        loading={record.loading && !record.data}
        onRemove={onRemove}
      />
      <Span className="text-[11.5px] leading-relaxed text-ink-400">
        Members can use this project — terminal, chats, secrets, uploads,
        browser. To add someone here they must first appear in the global Users
        panel (Account → Users).
      </Span>
    </>
  );
}

function AddMemberForm({ onAdd }: { onAdd: (email: string) => Promise<void> }) {
  const [email, setEmail] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const submit = async () => {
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
    <Div className="gap-2 rounded-md border border-line bg-tint p-2.5">
      <Div className="gap-2">
        <Input
          value={email}
          onChangeText={setEmail}
          onSubmitEditing={() => void submit()}
          placeholder="someone@example.com"
          keyboardType="email-address"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          className="h-9 w-full rounded border border-line bg-inset px-2.5 text-[13px] text-ink-50"
        />
        <Button
          onClick={() => void submit()}
          disabled={submitting}
          className={`${BTN_PRIMARY} h-8 justify-center px-2.5 text-[13px] font-medium`}
        >
          {submitting ? "Adding…" : "Add"}
        </Button>
      </Div>
      {err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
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
    <Div className="gap-2">
      {members.map((member) => (
        <MemberRow
          key={member}
          email={member}
          onRemove={() => onRemove(member)}
        />
      ))}
    </Div>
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
    <Div className="gap-1 rounded-md border border-line bg-tint px-3 py-2">
      <Div className="min-w-0 flex-row items-center gap-2">
        <Span className="min-w-0 flex-1 truncate text-[12.5px] text-ink-50">
          {email}
        </Span>
        <RemoveButton
          onClick={() => void remove()}
          disabled={busy}
          label={`Remove ${email}`}
          title="Remove member"
        />
      </Div>
      {err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
  );
}
