import { useState } from "react";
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

  const submit = async () => {
    if (submitting) return;
    const problem = protectedSecretForm.validate(draft, takenKeys, existing);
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

  return {
    draft,
    change,
    refusePaste,
    needsValue: protectedSecretForm.needsValue(draft, existing),
    siteHint: protectedSecretForm.siteHint(draft),
    submitting,
    error,
    submit,
  };
}
