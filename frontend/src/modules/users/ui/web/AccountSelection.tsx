import type { useHarnessAssignments } from "@/modules/users/hooks/useHarnessAssignments.ts";

export function AccountSelection({
  email,
  editor,
}: {
  email: string;
  editor: ReturnType<typeof useHarnessAssignments>;
}) {
  const { data, busy, keys } = editor;
  const open = editor.email === email;
  const accounts = data?.accounts ?? [];
  const owned = accounts.filter((a) => a.owner === email);
  const providers = [...new Set(accounts.map((a) => a.provider))];
  const removing = owned.some(
    (a) => !keys.includes(a.provider + ":" + a.accountId),
  );
  return (
    <div className="text-[12px]">
      <div className="flex items-center gap-2">
        <button
          type="button"
          className="shrink-0 text-accent-blue hover:underline disabled:opacity-60"
          disabled={busy}
          aria-expanded={open}
          aria-label={`Harness accounts for ${email}`}
          onClick={() => editor.edit(open ? "" : email)}
        >
          Harness accounts
        </button>
        <span className="truncate text-ink-300">
          {owned.map((a) => a.provider + " · " + a.label).join(", ") ||
            (data ? "None assigned" : "")}
        </span>
      </div>
      {open && (
        <div className="mt-2 space-y-2 border-t border-line pt-2">
          {editor.error && (
            <div role="alert" className="text-accent-red break-words">
              {editor.error}
            </div>
          )}
          {busy && (
            <div role="status" className="text-ink-300">
              Updating accounts…
            </div>
          )}
          {!busy && data && !providers.length && (
            <p className="text-ink-300">Add an account in Harnesses first.</p>
          )}
          {!busy &&
            providers.map((provider) => (
              <fieldset key={provider}>
                <legend className="text-[11px] font-medium text-ink-300 uppercase tracking-wide">
                  {provider}
                </legend>
                {accounts
                  .filter((a) => a.provider === provider)
                  .map((account) => {
                    const key = provider + ":" + account.accountId;
                    const taken = account.owner && account.owner !== email;
                    const disabled = !!taken || !!account.duplicate;
                    return (
                      <label
                        key={key}
                        className={`flex items-center gap-2 rounded px-1 py-1.5 ${disabled ? "text-ink-400" : "text-ink-100 cursor-pointer hover:bg-tint-strong"}`}
                      >
                        <input
                          type="checkbox"
                          checked={keys.includes(key)}
                          disabled={disabled}
                          onChange={() => editor.toggle(key)}
                        />
                        <span className="break-words min-w-0">
                          {account.label}
                        </span>
                        {disabled && (
                          <span
                            className="ml-auto truncate text-[11px]"
                            title={account.owner}
                          >
                            {account.duplicate
                              ? "Duplicate login"
                              : account.owner}
                          </span>
                        )}
                      </label>
                    );
                  })}
              </fieldset>
            ))}
          {!busy && removing && (
            <div className="text-accent-yellow">
              Removing an account stops this user’s active turns on it.
            </div>
          )}
          <div className="flex justify-end gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() => editor.edit("")}
              className="rounded px-2 py-1 text-ink-200 hover:bg-tint-strong"
            >
              Cancel
            </button>
            <button
              type="button"
              disabled={busy || !data || !providers.length}
              className="rounded px-2.5 py-1 bg-accent-blue/15 font-medium text-accent-blue hover:bg-accent-blue/25 disabled:opacity-50"
              onClick={() => void editor.save()}
            >
              Save accounts
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
