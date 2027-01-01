/** A secret agents can use through Remote. The server never returns its value. */
export interface ProtectedSecret {
  key: string;
  baseUrl: string;
  /** Unix seconds. */
  updatedAt: number;
  updatedBy: string;
}

/** What saving sends. Without `value`, the server keeps the stored one. */
export interface ProtectedSecretInput {
  value?: string;
  baseUrl: string;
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
  baseUrl: string;
}
