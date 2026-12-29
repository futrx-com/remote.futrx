import { PROTECTED_SECRET_MIN_VALUE_LENGTH } from "@/modules/projects/constants/protectedSecret.ts";
import type {
  ProtectedSecret,
  ProtectedSecretDraft,
  ProtectedSecretInput,
} from "@/modules/projects/models/protectedSecret.ts";

const VARIABLE_NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;
// A pattern rather than `new URL()`, which React Native only partly supports.
const SITE = /^https:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i;
// Such as http:, but not the host in api.example.com:8443.
const SCHEME = /^[a-z][a-z0-9+.-]*:(?!\d+(\/|$))/i;

/** Rules of the add/edit form. The server checks everything again. */
class ProtectedSecretFormLogic {
  /** The form's first contents: `existing` without its value, or a new secret. */
  draft(existing?: ProtectedSecret): ProtectedSecretDraft {
    return {
      key: existing?.key ?? "",
      value: "",
      baseUrl: existing?.baseUrl ?? "",
      outsideRuns: existing?.outsideRuns ?? false,
    };
  }

  /**
   * A stored value is only kept for the same site, so that nobody can send it
   * somewhere else by editing the secret.
   */
  needsValue(draft: ProtectedSecretDraft, existing?: ProtectedSecret): boolean {
    return this.site(draft) !== existing?.baseUrl;
  }

  /**
   * Why a pasted value cannot be used, or null. The one-line field would turn
   * its line breaks into spaces, which nobody could see in the hidden value.
   */
  pasteProblem(text: string): string | null {
    return /[\r\n]/.test(text.trim())
      ? "Nothing was pasted, because the value must be a single line."
      : null;
  }

  /** What to fix before saving, or null. */
  validate(
    draft: ProtectedSecretDraft,
    takenKeys: string[],
    existing?: ProtectedSecret,
  ): string | null {
    const key = draft.key.trim();
    if (!existing) {
      if (!key) return "Enter a name.";
      if (!VARIABLE_NAME.test(key)) {
        return "The name can only have letters, numbers and _, and can't start with a number.";
      }
      if (takenKeys.includes(key)) {
        return `${key} is already a protected secret. Edit it in the list instead.`;
      }
    }
    if (!draft.value && this.needsValue(draft, existing)) {
      return existing
        ? "Enter the value again, because the site changed."
        : "Enter the value.";
    }
    if (draft.value && draft.value.length < PROTECTED_SECRET_MIN_VALUE_LENGTH) {
      return `The value must have at least ${PROTECTED_SECRET_MIN_VALUE_LENGTH} characters.`;
    }
    if (!SITE.test(this.site(draft))) {
      return "Enter the site's https address, such as api.example.com.";
    }
    return null;
  }

  /** The request body. `value` is left out when the stored one is kept. */
  input(draft: ProtectedSecretDraft): ProtectedSecretInput {
    return {
      ...(draft.value ? { value: draft.value } : {}),
      baseUrl: this.site(draft),
      outsideRuns: draft.outsideRuns,
    };
  }

  /** Nobody has to type https://, but another scheme stays and is refused. */
  private site(draft: ProtectedSecretDraft): string {
    const typed = draft.baseUrl.trim().replace(/\/+$/, "");
    return !typed || SCHEME.test(typed) ? typed : `https://${typed}`;
  }
}

export const protectedSecretForm = new ProtectedSecretFormLogic();
