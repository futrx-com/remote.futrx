import { useState } from "react";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import type {
  ProtectedSecret,
  ProtectedSecretDraft,
  ProtectedSecretInput,
} from "@/modules/projects/models/protectedSecret.ts";
import { protectedSecretForm } from "@/modules/projects/services/protectedSecretForm.ts";

/**
 * The add/edit form of one protected secret. The draft lives here and nowhere
 * else, so the typed value is gone as soon as the form closes.
 */
export function useProtectedSecretForm({
  existing,
  takenKeys,
  onSave,
  onClose,
}: {
  /** The secret being edited; absent when adding one. */
  existing?: ProtectedSecret;
  takenKeys: string[];
  onSave: (key: string, input: ProtectedSecretInput) => Promise<void>;
  onClose: () => void;
}) {
  const { auth } = useAuthContext();
  const [draft, setDraft] = useState(() => protectedSecretForm.draft(existing));
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const change = (patch: Partial<ProtectedSecretDraft>) => {
    setDraft((current) => ({ ...current, ...patch }));
    setError(null);
  };

  /** Shows why a pasted value cannot be used; false lets the paste through. */
  const refusePaste = (text: string): boolean => {
    const problem = protectedSecretForm.pasteProblem(text);
    if (problem) setError(problem);
    return problem !== null;
  };

  const selectProtocol = (protocol: string) => {
    setDraft((current) => protectedSecretForm.select(current, protocol));
    setError(null);
  };

  // A single-line password input strips the line breaks of a private key.
  // Keep the pasted block here, and display only a masked indicator.
  const pasteKey = (text: string) => {
    if (!text.trim()) {
      setError("Copy the private key and paste it here.");
      return;
    }
    setDraft((current) =>
      current.protocol === "ssh" ? { ...current, value: text } : current,
    );
    setError(null);
  };

  const submit = async () => {
    if (submitting) return;
    const problem = protectedSecretForm.validate(
      draft,
      takenKeys,
      existing,
      auth.email,
    );
    setError(problem);
    if (problem) return;
    setSubmitting(true);
    try {
      await onSave(draft.key.trim(), protectedSecretForm.input(draft));
      onClose();
    } catch (failure) {
      setError((failure as Error).message);
      setSubmitting(false);
    }
  };

  const needsValue = protectedSecretForm.needsValue(
    draft,
    existing,
    auth.email,
  );
  return {
    draft,
    change,
    refusePaste,
    pasteKey,
    selectProtocol,
    fields: protectedSecretForm.fields(draft),
    warning: protectedSecretForm.warning(draft.protocol),
    valueLabel:
      draft.protocol === "ssh"
        ? "Private key"
        : draft.protocol === "http"
          ? "Value"
          : "Password",
    valueHint:
      existing && needsValue
        ? "Enter the value again to save these changes."
        : undefined,
    valuePlaceholder: !needsValue
      ? "Leave empty to keep the current value"
      : draft.protocol === "ssh"
        ? "Paste the complete private key"
        : draft.protocol === "http"
          ? "Paste the key, token or password"
          : "Enter the password",
    submitting,
    error,
    submit,
  };
}
