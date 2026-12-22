import type { useHarnessAssignments } from "@/modules/users/hooks/useHarnessAssignments.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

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
    <Div>
      <Div className="flex items-center gap-2">
        <Button
          className={`shrink-0 ${busy ? "opacity-60" : ""}`}
          disabled={busy}
          accessibilityState={{ expanded: open }}
          label={`Harness accounts for ${email}`}
          onClick={() => editor.edit(open ? "" : email)}
        >
          <Span className="text-[12px] text-accent-blue">Harness accounts</Span>
        </Button>
        <Span className="min-w-0 flex-1 truncate text-[12px] text-ink-300">
          {owned.map((a) => a.provider + " · " + a.label).join(", ") ||
            (data ? "None assigned" : "")}
        </Span>
      </Div>
      {open && (
        <Div className="mt-2 space-y-2 border-t border-line pt-2">
          {!!editor.error && (
            <Span
              accessibilityRole="alert"
              className="text-[12px] text-accent-red"
            >
              {editor.error}
            </Span>
          )}
          {busy && (
            <Span
              accessibilityRole="summary"
              className="text-[12px] text-ink-300"
            >
              Updating accounts…
            </Span>
          )}
          {!busy && data && !providers.length && (
            <Span className="text-[12px] text-ink-300">
              Add an account in Harnesses first.
            </Span>
          )}
          {!busy &&
            providers.map((provider) => (
              <Div key={provider} accessibilityRole="radiogroup">
                <Span className="text-[11px] font-medium uppercase tracking-wide text-ink-300">
                  {provider}
                </Span>
                {accounts
                  .filter((a) => a.provider === provider)
                  .map((account) => {
                    const key = provider + ":" + account.accountId;
                    const taken = account.owner && account.owner !== email;
                    const disabled = !!taken || !!account.duplicate;
                    const checked = keys.includes(key);
                    return (
                      <Button
                        key={key}
                        accessibilityRole="checkbox"
                        accessibilityState={{ checked, disabled }}
                        disabled={disabled}
                        onClick={() => editor.toggle(key)}
                        className={`flex items-center gap-2 rounded px-1 py-2 ${disabled ? "text-ink-400" : "text-ink-100"}`}
                      >
                        <Div
                          className={`h-4 w-4 flex-none items-center justify-center rounded border ${checked ? "border-accent-blue bg-accent-blue" : "border-line"}`}
                        >
                          {checked && (
                            <Ico
                              name="Check"
                              className="h-3 w-3 text-on-accent"
                            />
                          )}
                        </Div>
                        <Span className="min-w-0 flex-1 text-[12px]">
                          {account.label}
                        </Span>
                        {disabled && (
                          <Span className="truncate text-[11px]">
                            {account.duplicate
                              ? "Duplicate login"
                              : account.owner}
                          </Span>
                        )}
                      </Button>
                    );
                  })}
              </Div>
            ))}
          {!busy && removing && (
            <Span className="text-[12px] text-accent-yellow">
              Removing an account stops this user’s active turns on it.
            </Span>
          )}
          <Div className="flex justify-end gap-2">
            <Button
              disabled={busy}
              onClick={() => editor.edit("")}
              className="rounded px-2 py-1"
            >
              <Span className="text-[12px] text-ink-200">Cancel</Span>
            </Button>
            <Button
              disabled={busy || !data || !providers.length}
              className="rounded bg-accent-blue/15 px-2.5 py-1"
              onClick={() => void editor.save()}
            >
              <Span className="text-[12px] font-medium text-accent-blue">
                Save accounts
              </Span>
            </Button>
          </Div>
        </Div>
      )}
    </Div>
  );
}
