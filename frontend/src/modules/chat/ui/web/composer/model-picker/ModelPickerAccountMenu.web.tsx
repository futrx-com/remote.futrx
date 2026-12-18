import { useEffect, useRef } from "react";
import type { AgentAuthAccountsSnapshot } from "@/core/models/auth.ts";
import { Check, ChevronDown, Users } from "@/core/ui/web/icons.web.tsx";
import { useShortcutRules } from "@/core/hooks/useShortcutRules.ts";
import type { ChatProvider } from "@/modules/chat/models/chat.ts";
import type { ComposerProviderOption } from "@/modules/harnesses/models/harnessCapabilities.ts";

export function ModelPickerAccountMenu({
  viewed,
  accounts,
  chosenAccount,
  height,
  onPickAccount,
}: {
  viewed: ComposerProviderOption | undefined;
  accounts: AgentAuthAccountsSnapshot | undefined;
  chosenAccount: string;
  height: number;
  onPickAccount: (provider: ChatProvider, accountId: string) => void;
}) {
  const { shortcutService } = useShortcutRules();
  const selectedAccount = accounts?.items.find(
    (account) => account.id === chosenAccount,
  );
  const accountMenuRef = useRef<HTMLDetailsElement>(null);
  const accountSummaryRef = useRef<HTMLElement>(null);
  useEffect(() => {
    function closeAccountListOutside(event: Event) {
      const accountMenu = accountMenuRef.current;
      if (
        accountMenu?.open &&
        event.target instanceof Node &&
        !accountMenu.contains(event.target)
      ) {
        accountMenu.open = false;
      }
    }

    document.addEventListener("pointerdown", closeAccountListOutside);
    document.addEventListener("focusin", closeAccountListOutside);
    return () => {
      document.removeEventListener("pointerdown", closeAccountListOutside);
      document.removeEventListener("focusin", closeAccountListOutside);
    };
  }, []);

  if (!viewed || viewed.disabled || !accounts?.items.length) return null;
  const accountMissing = !!chosenAccount && !selectedAccount;

  return (
    <>
      <details
        key={viewed.value}
        ref={accountMenuRef}
        className="model-picker-account group relative z-10 mx-3 mb-2 flex-none"
        onKeyDown={(event) => {
          if (
            !shortcutService.isDismiss(event.nativeEvent) ||
            !event.currentTarget.open
          )
            return;
          event.preventDefault();
          event.stopPropagation();
          event.currentTarget.open = false;
          accountSummaryRef.current?.focus();
        }}
      >
        <summary
          ref={accountSummaryRef}
          className="flex min-h-11 cursor-pointer list-none items-center gap-2.5 rounded-lg px-2.5 hover:bg-tint-strong"
        >
          <Users
            className="h-4 w-4 flex-none text-ink-300"
            aria-hidden="true"
          />
          <span className="min-w-0 flex-1">
            <span className="block text-xs text-ink-300">Account</span>
            <span className="block truncate text-[13px] font-medium text-ink-50">
              {selectedAccount?.label || "Choose an account"}
            </span>
          </span>
          <ChevronDown
            className="h-4 w-4 flex-none text-ink-300 group-open:rotate-180"
            aria-hidden="true"
          />
        </summary>
        <div
          role="group"
          aria-label={`${viewed.label} accounts`}
          className="absolute inset-x-0 top-full mt-1 space-y-0.5 overflow-y-auto rounded-lg border border-line bg-raised p-1 shadow-pop scrollbar-thin"
          style={{ maxHeight: `min(7rem, calc(${height}px - 10rem))` }}
        >
          {accounts.items.map((account) => (
            <button
              key={account.id}
              type="button"
              aria-pressed={account.id === chosenAccount}
              className="flex min-h-11 w-full items-center gap-2 rounded-md px-2 text-left text-ink-100 hover:bg-tint-strong aria-pressed:bg-tint-active"
              onClick={() => {
                onPickAccount(viewed.value, account.id);
                if (accountMenuRef.current) accountMenuRef.current.open = false;
                accountSummaryRef.current?.focus();
              }}
            >
              <span className="min-w-0 flex-1">
                <span className="block truncate text-[13px] font-medium">
                  {account.label}
                </span>
                {account.email && account.email !== account.label && (
                  <span className="block truncate text-xs text-ink-300">
                    {account.email}
                  </span>
                )}
              </span>
              {account.id === chosenAccount && (
                <Check className="h-4 w-4 flex-none" aria-hidden="true" />
              )}
            </button>
          ))}
        </div>
      </details>
      {accountMissing && (
        <p className="px-3 pt-1.5 text-[11.5px] text-accent-yellow">
          This chat's account is no longer available. Choose another.
        </p>
      )}
    </>
  );
}
