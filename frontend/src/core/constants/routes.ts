/** Structural shape of a permission scope; `core/` stays independent of `modules/permissions`. */
interface PermissionScopeRef {
  kind: string;
  id?: string;
}

export type ApplicationPath = `/${string}`;

function applicationPath(path: ApplicationPath): ApplicationPath {
  return path;
}

/** Natural-key query for a permission-policy DELETE; platform scope sends no scopeId. */
function scopeQuery(
  keys: Record<string, string>,
  scope: PermissionScopeRef,
): string {
  const query = new URLSearchParams(keys);
  query.set("scopeKind", scope.kind);
  if (scope.id) query.set("scopeId", scope.id);
  return query.toString();
}

/**
 * Encodes a backend route for a URL while leaving its separators alone, so a
 * backend sees the path it declared ("kv/greeting") rather than an escaped one.
 */
function backendSuffix(path: string): string {
  const trimmed = path.replace(/^\/+/, "");
  if (!trimmed) return "";
  return `/${trimmed.split("/").map(encodeURIComponent).join("/")}`;
}

export const API_ROUTES = {
  authSession: "/auth/me",
  variableReview: "/api/vault/variable-review",
  googleOAuth: "/api/admin/auth/google",
  audit: {
    collection: (query: string) =>
      `/api/admin/audit${query ? `?${query}` : ""}`,
    export: (query: string) =>
      `/api/admin/audit/export${query ? `?${query}` : ""}`,
  },
  email: {
    settings: "/api/admin/email",
    test: "/api/admin/email/test",
  },
  chats: {
    collection: "/api/chats",
    item: (id: string) => `/api/chats/${encodeURIComponent(id)}`,
    read: (id: string) => `/api/chats/${encodeURIComponent(id)}/read`,
    unread: (id: string) => `/api/chats/${encodeURIComponent(id)}/unread`,
    fork: (id: string) => `/api/chats/${encodeURIComponent(id)}/fork`,
    fileDownload: (id: string, path: string) =>
      `/api/chats/${encodeURIComponent(id)}/files/download?path=${encodeURIComponent(path)}`,
    mediaOpen: (id: string, path: string) =>
      `/api/chats/${encodeURIComponent(id)}/media-open?path=${encodeURIComponent(path)}`,
    search: (id: string, query: string) =>
      `/api/chats/${encodeURIComponent(id)}/search?${query}`,
    searchMetadata: "/api/chats/search-metadata",
    searchAll: (query: string) =>
      `/api/chats/search${query ? `?${query}` : ""}`,
    transcript: (id: string, query: string) =>
      `/api/chats/${encodeURIComponent(id)}/transcript${query ? `?${query}` : ""}`,
    transcriptContent: (id: string, query: string) =>
      `/api/chats/${encodeURIComponent(id)}/transcript/content?${query}`,
    rewind: (id: string) => `/api/chats/${encodeURIComponent(id)}/rewind`,
  },
  harnessOptions: (provider: string) =>
    `/api/harness-options/${encodeURIComponent(provider)}`,
  agentAuth: {
    catalog: "/api/agent-auth",
    startCodeLogin: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/login/start`,
    submitCode: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/login/code`,
    submitPlan: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/login/plan`,
    cancelCodeLogin: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/login/cancel`,
    startDeviceLogin: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/login/device`,
    apiKey: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/login/api-key`,
    importAccount: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/accounts/import`,
    startAccountLogin: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/accounts/login`,
    activateAccount: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/accounts/activate`,
    accounts: (provider: string) =>
      `/api/${encodeURIComponent(provider)}/accounts`,
  },
  projects: {
    collection: "/api/projects",
    item: (id: string) => `/api/projects/${encodeURIComponent(id)}`,
    reorder: "/api/projects/reorder",
    start: (id: string) => `/api/projects/${encodeURIComponent(id)}/start`,
    stop: (id: string) => `/api/projects/${encodeURIComponent(id)}/stop`,
    restart: (id: string) => `/api/projects/${encodeURIComponent(id)}/restart`,
    container: (id: string) =>
      `/api/projects/${encodeURIComponent(id)}/container`,
    limits: (id: string) => `/api/projects/${encodeURIComponent(id)}/limits`,
    repairNetwork: (id: string) =>
      `/api/projects/${encodeURIComponent(id)}/repair-network`,
    apps: (id: string) => `/api/projects/${encodeURIComponent(id)}/apps`,
    secrets: (id: string) => `/api/projects/${encodeURIComponent(id)}/secrets`,
    secret: (id: string, key: string) =>
      `/api/projects/${encodeURIComponent(id)}/secrets/${encodeURIComponent(key)}`,
    protectedSecrets: (id: string) =>
      `/api/projects/${encodeURIComponent(id)}/vault`,
    protectedSecret: (id: string, key: string) =>
      `/api/projects/${encodeURIComponent(id)}/vault/${encodeURIComponent(key)}`,
    usage: (id: string, query = "") =>
      `/api/projects/${encodeURIComponent(id)}/usage${query ? `?${query}` : ""}`,
    shares: (id: string) => `/api/projects/${encodeURIComponent(id)}/shares`,
    share: (id: string, shareId: string) =>
      `/api/projects/${encodeURIComponent(id)}/shares/${encodeURIComponent(shareId)}`,
    access: (id: string) => `/api/projects/${encodeURIComponent(id)}/access`,
    accessMember: (id: string, email: string) =>
      `/api/projects/${encodeURIComponent(id)}/access/${encodeURIComponent(email)}`,
    applications: (id: string) =>
      `/api/projects/${encodeURIComponent(id)}/applications`,
    applicationInstallations: (id: string) =>
      `/api/projects/${encodeURIComponent(id)}/applications/installations`,
    application: (id: string, appId: string) =>
      `/api/projects/${encodeURIComponent(id)}/applications/${encodeURIComponent(appId)}`,
    applicationAction: (id: string, appId: string, action: string) =>
      `/api/projects/${encodeURIComponent(id)}/applications/${encodeURIComponent(appId)}/${action}`,
    applicationBackend: (id: string, appId: string, path = "") =>
      `/api/projects/${encodeURIComponent(id)}/applications/${encodeURIComponent(appId)}/backend${backendSuffix(path)}`,
  },
  applications: {
    catalog: "/api/applications/catalog",
    ui: "/api/applications/ui",
    uiAsset: (applicationId: string, assetPath: string) =>
      `/api/applications/catalog/${encodeURIComponent(applicationId)}/ui/${assetPath
        .split("/")
        .map(encodeURIComponent)
        .join("/")}`,
    developer: "/api/applications/developer",
    privateUpload: "/api/applications/developer/upload",
    marketplace: "/api/applications/marketplace",
    /** List stored releases or remove a package by ID. */
    packages: "/api/applications/packages",
    package: (packageId: string, uninstallInstalled: boolean) =>
      `/api/applications/packages/${encodeURIComponent(packageId)}${
        uninstallInstalled ? "?uninstall=true" : ""
      }`,
    collection: "/api/applications",
    installations: "/api/applications/installations",
    item: (appId: string) => `/api/applications/${encodeURIComponent(appId)}`,
    action: (appId: string, action: string) =>
      `/api/applications/${encodeURIComponent(appId)}/${action}`,
    /** An instance's Go backend: the bare prefix describes it, deeper paths call it. */
    backend: (appId: string, path = "") =>
      `/api/applications/${encodeURIComponent(appId)}/backend${backendSuffix(path)}`,
  },
  settings: "/api/me/settings",
  agentQuota: "/api/agent-quota",
  agentLimitResets: "/api/agent-limit-resets",
  security: {
    summary: "/api/me/security",
    password: "/api/me/security/password",
    enroll: "/api/me/security/2fa/enroll",
    confirm: "/api/me/security/2fa/confirm",
    disable: "/api/me/security/2fa/disable",
    regenerateRecoveryCodes: "/api/me/security/2fa/recovery-codes/regenerate",
    preferences: "/api/me/security/preferences",
    ackAlert: "/api/me/security/alerts/ack",
  },
  permissions: {
    definitions: "/api/admin/permissions/definitions",
    roles: "/api/admin/permissions/roles",
    role: (id: string, unbind = false) =>
      `/api/admin/permissions/roles/${encodeURIComponent(id)}${unbind ? "?unbind=true" : ""}`,
    assignments: "/api/admin/permissions/assignments",
    assignmentTarget: (target: {
      userEmail: string;
      permission: string;
      scope: PermissionScopeRef;
    }) =>
      `/api/admin/permissions/assignments?${scopeQuery(
        { userEmail: target.userEmail, permission: target.permission },
        target.scope,
      )}`,
    bindings: "/api/admin/permissions/bindings",
    bindingTarget: (target: {
      userEmail: string;
      roleId: string;
      scope: PermissionScopeRef;
    }) =>
      `/api/admin/permissions/bindings?${scopeQuery(
        { userEmail: target.userEmail, roleId: target.roleId },
        target.scope,
      )}`,
  },
  usage: {
    summary: (query: string) => `/api/usage/summary${query ? `?${query}` : ""}`,
    records: (query: string) => `/api/usage/records${query ? `?${query}` : ""}`,
    prices: "/api/admin/usage/prices",
    rebuild: "/api/admin/usage/rebuild",
  },
  push: {
    config: "/api/push/config",
    subscriptions: "/api/push/subscriptions",
    subscriptionStatus: "/api/push/subscriptions/status",
    test: "/api/push/test",
    presence: "/api/push/presence",
  },
  auth2fa: {
    verify: "/auth/2fa/verify",
    cancel: "/auth/2fa/cancel",
  },
  serverInfo: "/api/server/info",
  selfUpdate: {
    status: "/api/admin/update/status",
    releaseNotes: (tag: string) =>
      `/api/admin/update/release-notes?tag=${encodeURIComponent(tag)}`,
    check: "/api/admin/update/check",
    apply: "/api/admin/update/apply",
  },
  skills: (query: string) => `/api/skills?${query}`,
  agentCapabilities: (query: string) =>
    `/api/agent-capabilities${query ? `?${query}` : ""}`,
  uploads: "/api/uploads",
  users: {
    accounts: "/api/admin/harness-accounts",
    names: (emails: string[]) =>
      `/api/user-names?${new URLSearchParams(emails.map((email) => ["email", email]))}`,
    ownName: "/api/me/name",
    collection: "/api/admin/users",
    item: (email: string) => `/api/admin/users/${encodeURIComponent(email)}`,
    role: (email: string) =>
      `/api/admin/users/${encodeURIComponent(email)}/role`,
  },
} as const;

export const WEB_SOCKET_ROUTES = {
  workspace: applicationPath("/ws/workspace"),
  agentAuthStatus: (provider: string): ApplicationPath =>
    applicationPath(`/ws/agent-auth/${encodeURIComponent(provider)}`),
  chat: (chatId: string, sinceSeq: number): ApplicationPath => {
    const route = applicationPath(`/ws/chat/${encodeURIComponent(chatId)}`);
    return sinceSeq > 0 ? applicationPath(`${route}?since=${sinceSeq}`) : route;
  },
} as const;

// The chat media-open URL is the only chat route an embedded image or link
// may target with a click handler that opens the in-app viewer. Match the
// route shape so callers do not have to share a substring across files.
const CHAT_MEDIA_OPEN_PATTERN = /^\/api\/chats\/[^/?]+\/media-open\?/;

export function isChatMediaOpenUrl(url: string): boolean {
  return CHAT_MEDIA_OPEN_PATTERN.test(url);
}

// Only workspace addresses are routed in-app; every other same-origin link
// (downloads, /auth/logout, API URLs) keeps its normal full-page navigation.
export const WORKSPACE_LINK_SCOPE =
  /^\/(?:$|[?#]|chats\/|settings(?:$|[/?#])|projects\/[^/?#]+\/settings(?:$|[/?#]))/;
