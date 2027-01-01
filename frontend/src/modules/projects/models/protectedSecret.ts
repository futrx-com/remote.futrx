import type { SECRET_PROTOCOLS } from "@/modules/projects/constants/secretProtocols.ts";

export type SecretProtocol = (typeof SECRET_PROTOCOLS)[number]["value"];

/** Older HTTP secrets have just a base URL and no protocol. */
interface SecretDestination {
  protocol?: SecretProtocol;
  baseUrl?: string;
  host?: string;
  port?: number;
  username?: string;
  database?: string;
  hostKey?: string;
  appId?: string;
  smtpPort?: number;
}

/** A secret agents can use through Remote. The server never returns its value. */
export interface ProtectedSecret extends SecretDestination {
  key: string;
  /** Unix seconds. */
  updatedAt: number;
  updatedBy: string;
}

/** What saving sends. Without `value`, the server keeps the stored one. */
export interface ProtectedSecretInput extends SecretDestination {
  value?: string;
}

/** A project with existing variables its managers should review. */
export interface VariableReviewProject {
  projectId: string;
  name: string;
}

export interface VariableReviewState {
  email: string;
  projects: VariableReviewProject[];
  load: (email: string) => Promise<void>;
  dismiss: () => Promise<void>;
}

export interface ProtectedSecretsRecord {
  loading: boolean;
  data?: ProtectedSecret[];
  error?: string;
}

/** The open form's fields as typed. Held only by the form, never lifted. */
export interface ProtectedSecretDraft {
  key: string;
  value: string;
  protocol: SecretProtocol;
  baseUrl: string;
  host: string;
  port: string;
  username: string;
  database: string;
  hostKey: string;
  appId: string;
  smtpPort: string;
}

/** Visible address and account fields shared by both forms. */
export interface SecretDestinationField {
  name: Exclude<keyof SecretDestination, "protocol">;
  label: string;
  placeholder?: string;
  hint?: string;
  numeric?: boolean;
}
