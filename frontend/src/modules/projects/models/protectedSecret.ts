export type ProtectedSecretAuthType = "bearer" | "basic" | "header" | "query";

/** How the site expects the secret. */
export interface ProtectedSecretAuth {
  type: ProtectedSecretAuthType;
  /** The username, header or URL parameter; unused for a bearer token. */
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
}
