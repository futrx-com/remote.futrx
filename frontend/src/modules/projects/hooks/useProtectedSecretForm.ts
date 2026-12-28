import { useState } from "react";
import { PROTECTED_SECRET_AUTH_METHODS } from "@/modules/projects/constants/protectedSecret.ts";
import type {
  ProtectedSecret,
  ProtectedSecretAuthType,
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
  const [advanced, setAdvanced] = useState(false);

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
    if (problem) {
      // The field to fix must be visible.
      if (problem === protectedSecretForm.advancedProblem(draft)) {
        setAdvanced(true);
      }
      return;
    }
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
    changeAuthType: (type: ProtectedSecretAuthType) =>
      change(protectedSecretForm.changeAuthType(type, existing)),
    /** The extra name this login method needs, if any. */
    authName: PROTECTED_SECRET_AUTH_METHODS[draft.authType].name,
    needsValue: protectedSecretForm.needsValue(draft, existing),
    defaultAddressVariable: protectedSecretForm.defaultAddressVariable(
      draft.key,
    ),
    advanced,
    toggleAdvanced: () => setAdvanced((open) => !open),
    submitting,
    error,
    submit,
  };
}
