import { useEffect, useState, type SyntheticEvent } from "react";
import { Loader, Users } from "@/core/ui/web/icons.tsx";
import { MAX_DISPLAY_NAME_LENGTH } from "@/modules/users/constants/user-roles.ts";

/** What the signed-in user is called in chats, instead of their email. */
export function DisplayNameSettings({
  email,
  current,
  onSave,
}: {
  email: string;
  /** The saved name; undefined while it loads. */
  current?: string;
  onSave: (name: string) => Promise<void>;
}) {
  const [name, setName] = useState(current ?? "");
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string>();

  useEffect(() => setName(current ?? ""), [current]);

  const edit = (value: string) => {
    setSaved(false);
    setName(value);
  };

  const unchanged = current === undefined || name.trim() === current;

  const submit = async (event: SyntheticEvent) => {
    event.preventDefault();
    if (unchanged || saving) return;
    setSaving(true);
    setSaved(false);
    setError(undefined);
    try {
      await onSave(name);
      setSaved(true);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setSaving(false);
    }
  };

  return (
    <section className="overflow-hidden rounded-card border border-line bg-surface">
      <header className="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div className="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint text-ink-300">
          <Users className="h-4 w-4" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="text-[14.5px] font-semibold text-ink-50">
            Your name
          </div>
          <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
            Shown under your messages instead of your email.
          </div>
        </div>
      </header>
      <form className="space-y-2 p-4" onSubmit={submit}>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <input
            type="text"
            value={name}
            placeholder={email}
            maxLength={MAX_DISPLAY_NAME_LENGTH}
            disabled={current === undefined}
            onInput={(event) => edit(event.currentTarget.value)}
            aria-label="Your name"
            autoComplete="name"
            className="h-10 flex-1 min-w-0 rounded-md border border-line bg-inset px-3 text-[13px] text-ink-50 outline-none placeholder:text-ink-400 focus:border-accent-blue/60 focus:ring-1 focus:ring-accent-blue/25"
          />
          <button
            type="submit"
            disabled={unchanged || saving}
            className="btn btn-primary btn-sm text-[13px] font-medium disabled:opacity-50 inline-flex items-center justify-center gap-2"
          >
            {saving && <Loader className="w-3.5 h-3.5 animate-spin" />}
            Save
          </button>
        </div>
        <div className="text-[12px]" role="status">
          {error ? (
            <span className="text-accent-red">{error}</span>
          ) : saved ? (
            <span className="text-accent-green">Name saved</span>
          ) : null}
        </div>
      </form>
    </section>
  );
}
