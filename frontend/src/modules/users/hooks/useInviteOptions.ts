import { useState } from "preact/hooks";
import type { InviteMethod } from "@/modules/users/models/user.ts";
import { inviteFormState } from "@/modules/users/services/inviteFormState.ts";
export function useInviteOptions(
  googleConfigured: boolean,
  smtpConfigured: boolean,
) {
  const [method, setMethod] = useState<InviteMethod | null>(null);
  const [sendEmail, setSendEmail] = useState<boolean | null>(null);
  return {
    view: inviteFormState.view(
      { googleConfigured, smtpConfigured },
      { method, sendEmail },
    ),
    setMethod,
    setSendEmail,
  };
}
