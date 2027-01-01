import { useState } from "react";
import { useStore } from "zustand";
import type { LimitResetGuide } from "@/core/models/auth.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { limitResetService } from "@/modules/usage/services/limitResetService.ts";
import { limitResetStore } from "@/modules/usage/state/limitResetStore.ts";

/** One account's resets, and using one after a confirmation. Returns null for
 *  an account whose provider offers no resets through Remote. */
export function useAccountLimitResets({
  provider,
  accountId,
  name,
  guide,
}: {
  provider: string;
  accountId: string;
  /** What the confirmation calls the account. */
  name: string;
  /** What the provider says about its resets. */
  guide?: LimitResetGuide;
}) {
  const { accounts, use } = useStore(limitResetStore);
  const confirm = useConfirm();
  const [used, setUsed] = useState(false);
  const resets = limitResetService.forAccount(accounts, provider, accountId);
  if (!resets) return null;

  async function useNext(current: NonNullable<typeof resets>) {
    // One attempt for the life of the dialog: its retry repeats this request.
    const request = {
      provider,
      accountId,
      resetId: limitResetService.next(current)?.id,
      attemptId: limitResetService.newAttemptId(),
    };
    setUsed(false);
    const confirmed = await confirm({
      title: `Use a limit reset on ${name}?`,
      description: "A used reset cannot be given back.",
      message: limitResetService.consequence(current, guide),
      confirmLabel: "Use reset",
      pendingLabel: "Resetting...",
      tone: "neutral",
      action: async () => {
        const outcome = await use(request).catch((error: unknown) => {
          throw new Error(limitResetService.failure(error));
        });
        const refusal = limitResetService.refusal(outcome);
        if (refusal) throw new Error(refusal);
      },
    });
    if (confirmed) setUsed(true);
  }

  return {
    summary: limitResetService.summary(resets),
    available: resets.available > 0,
    used,
    useNext: () => void useNext(resets),
  };
}
