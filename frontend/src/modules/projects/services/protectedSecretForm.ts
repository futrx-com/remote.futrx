import { SECRET_PROTOCOLS } from "@/modules/projects/constants/secretProtocols.ts";
import type {
  ProtectedSecret,
  ProtectedSecretDraft,
  ProtectedSecretInput,
  SecretDestinationField,
  SecretProtocol,
} from "@/modules/projects/models/protectedSecret.ts";

const VARIABLE_NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;
// A pattern rather than `new URL()`, which React Native only partly supports.
const SITE = /^https?:\/\/[^\s/?#@]+(\/[^\s?#]*)?$/i;
// Such as ssh:, but not the host in api.example.com:8443.
const SCHEME = /^[a-z][a-z0-9+.-]*:(?!\d+(\/|$))/i;

/** Rules of the add/edit form. The server checks everything again. */
class ProtectedSecretFormLogic {
  /** The form's first contents: `existing` without its value, or a new secret. */
  draft(existing?: ProtectedSecret): ProtectedSecretDraft {
    return {
      key: existing?.key ?? "",
      value: "",
      protocol: existing?.protocol || "http",
      baseUrl: existing?.baseUrl ?? "",
      host: existing?.host ?? "",
      port: existing?.port ? String(existing.port) : "",
      username: existing?.username ?? "",
      database: existing?.database ?? "",
      hostKey: existing?.hostKey ?? "",
      appId: existing?.appId ?? "",
      smtpPort: existing?.smtpPort ? String(existing.smtpPort) : "",
    };
  }

  /** Don't carry credentials or addresses across protocols. */
  select(draft: ProtectedSecretDraft, value: string): ProtectedSecretDraft {
    const option = SECRET_PROTOCOLS.find((item) => item.value === value);
    if (!option || option.value === draft.protocol) return draft;
    return {
      ...this.draft(),
      key: draft.key,
      protocol: option.value,
      port: option.port,
      smtpPort: option.value === "email" ? "465" : "",
    };
  }

  /** These are the only destination fields sent when saving. */
  fields(draft: ProtectedSecretDraft): SecretDestinationField[] {
    const { protocol } = draft;
    if (protocol === "http") {
      return [
        {
          name: "baseUrl",
          label: "Site",
          placeholder: "api.example.com",
          hint: this.siteHint(draft),
        },
      ];
    }
    const mail =
      protocol === "email" || protocol === "smtp" || protocol === "imap";
    const user: SecretDestinationField = {
      name: "username",
      label: mail ? "Email address" : "Username",
      placeholder: mail ? "you@example.com" : "user",
    };
    const fields: SecretDestinationField[] = [
      {
        name: "host",
        label: "Host",
        placeholder: mail ? "mail.example.com" : "server.example.com",
      },
      {
        name: "port",
        label: protocol === "email" ? "IMAP port" : "Port",
        numeric: true,
      },
    ];
    if (protocol === "email") {
      fields.splice(1, 0, user);
      fields.push({ name: "smtpPort", label: "SMTP port", numeric: true });
    } else {
      fields.push(user);
    }
    if (mail) {
      fields.push({
        name: "appId",
        label: "App ID",
        placeholder: "my-mail",
        hint: "Enter the ID of the app allowed to use this mailbox.",
      });
    } else if (protocol === "ssh") {
      fields.push({
        name: "hostKey",
        label: "Server public key",
        placeholder: "ssh-ed25519 AAAA…",
        hint: "Get the OpenSSH host key from the server administrator. Remote checks it at each login.",
      });
    } else {
      fields.push({
        name: "database",
        label: "Database",
        placeholder: "my_database",
      });
    }
    return fields;
  }

  /** Changing the endpoint, login or authorized app requires a fresh value. */
  needsValue(
    draft: ProtectedSecretDraft,
    existing?: ProtectedSecret,
    editor?: string,
  ): boolean {
    if (!existing || draft.protocol !== (existing.protocol || "http"))
      return true;
    if (existing.appId && editor !== undefined && existing.updatedBy !== editor)
      return true;
    const destination = this.destination(draft);
    return this.fields(draft).some(
      ({ name }) => destination[name] !== existing[name],
    );
  }

  /** Explain the scope of access before credentials are saved. */
  warning(protocol: SecretProtocol): string {
    switch (protocol) {
      case "http":
        return "Project agents, terminals and services can use this secret for requests to the saved site.";
      case "ssh":
        return "Agents can do everything this user can do, including taking full control of the server if allowed. Use a limited SSH account.";
      case "mysql":
      case "postgresql":
        return "Agents can run any query this user can run. Grant only the database permissions they need.";
      default:
        return "Only your account in the named app can use this mail login. Choose a trusted app and use TLS ports.";
    }
  }

  /** What to know about the site, which depends on what is typed. */
  siteHint(draft: ProtectedSecretDraft): string {
    return /^http:/i.test(draft.baseUrl.trim())
      ? "With http://, the key is sent unencrypted. Use it only if the site has no https://."
      : "Where this key is used. Not sure? Ask your agent.";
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
    editor?: string,
  ): string | null {
    const key = draft.key.trim();
    if (!existing) {
      if (!key) return "Enter a name.";
      if (!VARIABLE_NAME.test(key)) {
        return "The name can only have letters, numbers and _, and can't start with a number.";
      }
      if (takenKeys.includes(key)) {
        return `${key} is already a secret. Edit it in the list instead.`;
      }
    }
    if (!draft.value && this.needsValue(draft, existing, editor)) {
      return existing
        ? "Enter the value again to save these changes."
        : "Enter the value.";
    }
    if (draft.protocol === "http" && !SITE.test(this.site(draft))) {
      return "Enter the site's web address, such as api.example.com.";
    }
    for (const { name, label, numeric } of this.fields(draft)) {
      const field = draft[name].trim();
      if (!field) return `Enter the ${label.toLowerCase()}.`;
      if (
        numeric &&
        (!/^\d+$/.test(field) || Number(field) < 1 || Number(field) > 65535)
      ) {
        return `Enter a number from 1 to 65535 for the ${label.toLowerCase()}.`;
      }
      if (
        name === "host" &&
        !/^[a-z0-9][a-z0-9.-]{0,251}[a-z0-9]$/i.test(field)
      ) {
        return "Enter the host without a scheme, port or path.";
      }
      if (
        name === "username" &&
        (draft.protocol === "email" ||
          draft.protocol === "imap" ||
          draft.protocol === "smtp") &&
        !/^[^\s@]+@[^\s@]+$/.test(field)
      ) {
        return "Enter the full email address for your mailbox.";
      }
      if (name === "smtpPort" && Number(field) === Number(draft.port)) {
        return "Use different ports for SMTP and IMAP.";
      }
      if (name === "appId" && !/^[a-z0-9][a-z0-9-]{0,63}$/.test(field)) {
        return "Use lowercase letters, numbers and hyphens for the app ID.";
      }
    }
    return null;
  }

  /** The request body. `value` is left out when the stored one is kept. */
  input(draft: ProtectedSecretDraft): ProtectedSecretInput {
    return {
      ...(draft.value ? { value: draft.value } : {}),
      ...this.destination(draft),
    };
  }

  private destination(draft: ProtectedSecretDraft): ProtectedSecretInput {
    const destination: ProtectedSecretInput = { protocol: draft.protocol };
    for (const { name } of this.fields(draft)) {
      if (name === "port" || name === "smtpPort")
        destination[name] = Number(draft[name]);
      else if (name === "baseUrl") destination[name] = this.site(draft);
      else destination[name] = draft[name].trim();
    }
    return destination;
  }

  /** Nobody has to type https://. Another scheme stays: http:// or a refused one. */
  private site(draft: ProtectedSecretDraft): string {
    const typed = draft.baseUrl.trim().replace(/\/+$/, "");
    return !typed || SCHEME.test(typed) ? typed : `https://${typed}`;
  }
}

export const protectedSecretForm = new ProtectedSecretFormLogic();
