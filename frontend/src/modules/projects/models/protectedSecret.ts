/** "auto" puts the value where the agent's own tool sends the placeholder. */
export type ProtectedSecretAuthType =
  "auto" | "bearer" | "basic" | "header" | "query";

/** How the site expects the secret. */
export interface ProtectedSecretAuth {
  type: ProtectedSecretAuthType;
  /** The username, header or URL parameter; unused for "auto" and "bearer". */
  name?: string;
}

/** A secret agents can use through Remote. The server never returns its value. */
export interface ProtectedSecret {
  key: string;
  baseUrl: string;
  auth: ProtectedSecretAuth;
  /** Allowed requests, such as "GET /servers/**", relative to `baseUrl`. */
  rules: string[];
  /** The environment variable agents get the secret's address in. */
  addressVariable: string;
  /** Terminals, services and scripts can use it too, not only agent runs. */
  outsideRuns: boolean;
  /** Unix seconds. */
  updatedAt: number;
  updatedBy: string;
}

/** What saving sends. Without `value`, the server keeps the stored one. */
export interface ProtectedSecretInput {
  value?: string;
  baseUrl: string;
  auth: ProtectedSecretAuth;
  rules: string[];
  addressVariable: string;
  outsideRuns: boolean;
}

/** The secrets of one project to replace, because agents could read them. */
export interface SecretsToReplace {
  projectId: string;
  name: string;
  keys: string[];
}

/** The notice about them, shared by the sidebar and the secrets page. */
export interface SecretsToReplaceState {
  projects: SecretsToReplace[];
  load: () => Promise<void>;
  /** Asks again after a secret of this project changed, if it was listed. */
  changed: (projectId: string) => Promise<void>;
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
  baseUrl: string;
  authType: ProtectedSecretAuthType;
  authName: string;
  /** One rule per line. */
  rules: string;
  /** Empty means the default name. */
  addressVariable: string;
  outsideRuns: boolean;
}
