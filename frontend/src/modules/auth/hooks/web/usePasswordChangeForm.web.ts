import { useLayoutEffect, useRef, useState } from "preact/hooks";
import type { PasswordChangeInput } from "@/modules/auth/models/web/security.web.ts";
import { passwordChangeFormState } from "@/modules/auth/services/web/passwordChangeFormState.web.ts";

export function usePasswordChangeForm({
  twoFactorEnabled,
  changePassword,
}: {
  twoFactorEnabled: boolean;
  changePassword: (input: PasswordChangeInput) => Promise<void>;
}) {
  // Keep credentials in the form only, outside shared or persisted state.
  const formRef = useRef<HTMLFormElement>(null);
  const submitting = useRef(false);
  const mounted = useRef(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState(false);

  useLayoutEffect(() => {
    mounted.current = true;
    const form = formRef.current;
    return () => {
      mounted.current = false;
      // Capture the node before Preact clears its ref; wipe detached nodes too.
      form?.reset();
      form?.querySelectorAll("input").forEach((input) => {
        input.value = "";
      });
    };
  }, []);

  async function submit(form: HTMLFormElement) {
    if (submitting.current) return;
    setError(null);
    setSuccess(false);
    const fields = new FormData(form);
    const submission = passwordChangeFormState.prepareSubmission({
      currentPassword: String(fields.get("currentPassword") ?? ""),
      newPassword: String(fields.get("newPassword") ?? ""),
      confirmation: String(fields.get("confirmation") ?? ""),
      code: String(fields.get("code") ?? ""),
      twoFactorEnabled,
    });
    if (!submission.valid) {
      setError(submission.error);
      return;
    }
    submitting.current = true;
    setBusy(true);
    try {
      await changePassword(submission.input);
      form.reset();
      if (mounted.current) setSuccess(true);
    } catch (cause) {
      if (mounted.current) {
        setError(
          cause instanceof Error ? cause.message : "Could not change password.",
        );
      }
    } finally {
      submitting.current = false;
      if (mounted.current) setBusy(false);
    }
  }

  return { formRef, submit, busy, error, success };
}
