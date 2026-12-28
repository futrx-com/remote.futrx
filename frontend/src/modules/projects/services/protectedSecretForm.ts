import {
  PROTECTED_SECRET_AUTH_METHODS,
  PROTECTED_SECRET_EVERYTHING_RULE,
  PROTECTED_SECRET_MIN_VALUE_LENGTH,
} from "@/modules/projects/constants/protectedSecret.ts";
import type {
  ProtectedSecret,
  ProtectedSecretAuth,
  ProtectedSecretAuthType,
  ProtectedSecretDraft,
  ProtectedSecretInput,
} from "@/modules/projects/models/protectedSecret.ts";

const VARIABLE_NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;
// A pattern rather than `new URL()`, which React Native only partly supports.
const SITE = /^https:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i;
// Such as http:, but not the host in api.example.com:8443.
const SCHEME = /^[a-z][a-z0-9+.-]*:(?!\d+(\/|$))/i;
const RULE = /^(\*|[A-Za-z]+)\s+\/\S*$/;

/** Rules of the add/edit form. The server checks everything again. */
class ProtectedSecretFormLogic {
  /** The form's first contents: `existing` without its value, or a new secret. */
  draft(existing?: ProtectedSecret): ProtectedSecretDraft {
    if (!existing) {
      return {
        key: "",
        value: "",
        baseUrl: "",
        authType: "auto",
        authName: "",
        rules: PROTECTED_SECRET_EVERYTHING_RULE,
        addressVariable: "",
        outsideRuns: false,
      };
    }
    const { key, baseUrl, auth, rules, addressVariable, outsideRuns } =
      existing;
    return {
      key,
      value: "",
      baseUrl,
      authType: auth.type,
      authName: auth.name ?? "",
      rules: rules.join("\n"),
      addressVariable:
        addressVariable === this.defaultAddressVariable(key)
          ? ""
          : addressVariable,
      outsideRuns,
    };
  }

  /** A name typed for one login method means nothing to another. */
  changeAuthType(
    authType: ProtectedSecretAuthType,
    existing?: ProtectedSecret,
  ): Pick<ProtectedSecretDraft, "authType" | "authName"> {
    const saved = existing?.auth.type === authType ? existing.auth.name : "";
    return { authType, authName: saved ?? "" };
  }

  defaultAddressVariable(key: string): string {
    return `${key.trim() || "NAME"}_URL`;
  }

  /**
   * A stored value is only kept for the same site and login method, so that
   * nobody can send it somewhere else by editing the secret.
   */
  needsValue(draft: ProtectedSecretDraft, existing?: ProtectedSecret): boolean {
    if (!existing) return true;
    const auth = this.auth(draft);
    return (
      this.site(draft) !== existing.baseUrl ||
      auth.type !== existing.auth.type ||
      (auth.name ?? "") !== (existing.auth.name ?? "")
    );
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
        ? "Enter the value again, because the site or how it expects the value changed."
        : "Enter the value.";
    }
    if (draft.value && draft.value.length < PROTECTED_SECRET_MIN_VALUE_LENGTH) {
      return `The value must have at least ${PROTECTED_SECRET_MIN_VALUE_LENGTH} characters.`;
    }
    if (!SITE.test(this.site(draft))) {
      return "Enter the site's https address, such as api.example.com.";
    }
    return this.advancedProblem(draft);
  }

  /** What to fix under "Advanced", or null. */
  advancedProblem(draft: ProtectedSecretDraft): string | null {
    const name = PROTECTED_SECRET_AUTH_METHODS[draft.authType].name;
    if (name && !draft.authName.trim()) {
      return `Enter the ${name.label.toLowerCase()}.`;
    }
    const rules = this.rules(draft);
    if (rules.length === 0) return "Allow at least one request.";
    const invalid = rules.find((rule) => !RULE.test(rule));
    if (invalid) {
      return `"${invalid}" is not an allowed request. Write it like GET /servers/**.`;
    }
    const address = draft.addressVariable.trim();
    if (address && !VARIABLE_NAME.test(address)) {
      return "The address variable can only have letters, numbers and _, and can't start with a number.";
    }
    return null;
  }

  /** The request body. `value` is left out when the stored one is kept. */
  input(draft: ProtectedSecretDraft): ProtectedSecretInput {
    return {
      ...(draft.value ? { value: draft.value } : {}),
      baseUrl: this.site(draft),
      auth: this.auth(draft),
      rules: this.rules(draft),
      addressVariable:
        draft.addressVariable.trim() || this.defaultAddressVariable(draft.key),
      outsideRuns: draft.outsideRuns,
    };
  }

  /** Nobody has to type https://, but another scheme stays and is refused. */
  private site(draft: ProtectedSecretDraft): string {
    const typed = draft.baseUrl.trim().replace(/\/+$/, "");
    return !typed || SCHEME.test(typed) ? typed : `https://${typed}`;
  }

  private auth(draft: ProtectedSecretDraft): ProtectedSecretAuth {
    return PROTECTED_SECRET_AUTH_METHODS[draft.authType].name
      ? { type: draft.authType, name: draft.authName.trim() }
      : { type: draft.authType };
  }

  private rules(draft: ProtectedSecretDraft): string[] {
    return draft.rules
      .split("\n")
      .map((line) => line.trim())
      .filter(Boolean);
  }
}

export const protectedSecretForm = new ProtectedSecretFormLogic();
