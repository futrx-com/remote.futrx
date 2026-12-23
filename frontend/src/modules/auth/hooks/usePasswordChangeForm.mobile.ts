import { useRef, useState } from "react";
import type { PasswordChangeInput } from "@/modules/auth/models/security";
import { passwordChangeFormState } from "@/modules/auth/services/passwordChangeFormState";

const empty = {
  currentPassword: "",
  newPassword: "",
  confirmation: "",
  code: "",
};

export function usePasswordChangeForm(
  twoFactorEnabled: boolean,
  changePassword: (input: PasswordChangeInput) => Promise<void>,
) {
  const [fields, setFields] = useState(empty);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [success, setSuccess] = useState(false);
  const submitting = useRef(false);

  function setField(key: keyof typeof empty, value: string) {
    setFields((current) => ({ ...current, [key]: value }));
    setSuccess(false);
  }

  async function submit() {
    if (submitting.current) return;
    const result = passwordChangeFormState.prepareSubmission({
      ...fields,
      twoFactorEnabled,
    });
    setSuccess(false);
    if (!result.valid) {
      setError(result.error);
      return;
    }
    submitting.current = true;
    setBusy(true);
    setError("");
    try {
      await changePassword(result.input);
      setFields(empty);
      setSuccess(true);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }

  return { fields, setField, busy, error, success, submit };
}
