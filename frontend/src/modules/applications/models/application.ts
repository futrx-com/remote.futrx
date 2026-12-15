// Installable applications ("Applications" tab): databases and other services
// a user installs with one click, globally or scoped to a project. Mirrors the
// backend service/applications model.

export interface MarketplaceListing {
  id: string;
  name: string;
  description: string;
  version: string;
  localVersion?: string;
  available: boolean;
  update: boolean;
  installed: boolean;
}

export type AppScope = "global" | "project";

export type AppInstanceStatus = "installing" | "running" | "stopped" | "error";

interface AppEnvVar {
  key: string;
  label?: string;
  required?: boolean;
  secret?: boolean;
  default?: string;
  format?: "json";
  generate?: string;
}

interface AppPort {
  internal: number;
  defaultExternal: number;
  protocol?: string;
  bindAddress?: string;
}

interface AppApplicationService {
  name: string;
  description?: string;
  command: string[];
  user?: string;
  group?: string;
  restart?: string;
  restartSec?: number;
  environment?: Array<{
    key: string;
    fromEnv: string;
    encoding: "base64";
  }>;
  hardening?: {
    noNewPrivileges?: boolean;
    privateTmp?: boolean;
    protectHome?: boolean;
    protectSystem?: "true" | "full" | "strict";
  };
}

/**
 * Browser-side extension an application ships in its `ui/` directory. Present only
 * when the application has one; paths are relative to `ui/` and already validated by
 * the backend, so the SPA can load them without existence checks.
 */
interface AppApplicationUI {
  /** ES module whose default export is called with the extension API. */
  entry?: string;
  /** Stylesheets injected into the document, in order. */
  styles?: string[];
  /** HTML fragments the entry module loads by name. */
  views?: Record<string, string>;
}

/** Who the server lets reach an application's backend. */
type AppBackendAccess = "registered" | "admin";

/**
 * Go backend an application ships in its `backend/` directory. Present only when the
 * application has one; the SPA never sees the source, only that it exists and how it
 * may be called.
 */
interface AppApplicationBackend {
  access?: AppBackendAccess;
  timeoutMs?: number;
}

/** One versioned event a manifest publisher allows its backend to emit. */
interface AppEventDeclaration {
  name: string;
  version: number;
  description?: string;
}

/** A publisher name is local to its application until Remote qualifies it. */
interface AppPublisherDeclaration {
  name: string;
  events: AppEventDeclaration[];
}

/** Event names consumed from a canonical publisher such as `remote.applications`. */
interface AppEventSubscription {
  publisher: string;
  events: string[];
}

/** One endpoint a running backend advertises. */
interface AppBackendRoute {
  method: string;
  path: string;
  description?: string;
}

/** What a running backend reports about itself. */
export interface AppBackendDescriptor {
  instanceId: string;
  applicationId: string;
  descriptor: {
    name: string;
    version?: string;
    apiVersion: number;
    routes?: AppBackendRoute[];
    /** Derived from whether the backend implements the optional event capability. */
    publishesEvents?: boolean;
    /** Derived from whether the backend implements the optional event capability. */
    subscribesEvents?: boolean;
  };
  access: AppBackendAccess;
  timeoutMs: number;
}

/**
 * One running backend an extension may call. An application installed both globally
 * and in a project runs one process per install, so an extension addresses an
 * instance rather than an application.
 */
export interface AppBackendInstance {
  instanceId: string;
  scope: AppScope;
  projectId?: string;
}

/**
 * Where a catalog entry came from. `builtin` entries ship inside the server;
 * `uploaded` ones came from a package an administrator uploaded and can be
 * removed again.
 */
type AppApplicationSource = "builtin" | "uploaded";

/** One catalog entry loaded from applications/<id>/application.json. */
export interface AppApplication {
  id: string;
  name: string;
  description?: string;
  category?: string;
  version?: string;
  /**
   * Built-in icon key (`"database"`, `"cache"`, …) or a path to an image the
   * catalog entry ships in its own `ui/` (`"ui/assets/logo.svg"`).
   */
  icon?: string;
  /** Decided by the server, never by the package: see {@link AppApplicationSource}. */
  source?: AppApplicationSource;
  /**
   * Capabilities inferred by the server from infra/, backend/, and ui/.
   */
  needsContainer?: boolean;
  container?: { commands?: string[]; buildVersion: string };
  needsPort?: boolean;
  scopes: AppScope[];
  port: AppPort;
  env?: AppEnvVar[];
  service?: AppApplicationService;
  /** Project HTTP service; /apps/<slug>/<application-id>/ launches its isolated app origin. */
  web?: { port: number; subdomain?: string };
  /** Optional script that removes application-owned packages and files on uninstall. */
  uninstall?: string;
  /** Set when the application ships a `ui/` extension. */
  ui?: AppApplicationUI;
  /** Set when the application ships a `backend/` Go backend. */
  backend?: AppApplicationBackend;
  /** Event families this application's backend may publish. */
  publishers?: AppPublisherDeclaration[];
  /** Canonically named event families delivered to running backend instances. */
  subscriptions?: AppEventSubscription[];
  /** Actions this application defines; each is registered as `app.<id>.<action>`. */
  permissions?: AppApplicationPermission[];
}

/** One permission an application declares in its manifest. */
export interface AppApplicationPermission {
  action: string;
  description: string;
  scope: "project" | "platform";
  baseline?: "none" | "admin" | "authenticated" | "project-member";
}

/**
 * One extension the signed-in user should load, with where it was installed.
 * A globally installed application applies everywhere; a project-installed one only
 * inside those projects.
 */
export interface AppUIExtension {
  application: AppApplication;
  global: boolean;
  projectIds?: string[];
  /** Running instances of this application whose backend the extension may call. */
  backends?: AppBackendInstance[];
}

/** API-safe view of one installed instance (secret env values redacted). */
export interface AppInstance {
  id: string;
  applicationId: string;
  /** The application.json version this copy was last installed from. */
  applicationVersion?: string;
  name: string;
  scope: AppScope;
  projectId?: string;
  containerName: string;
  deviceName: string;
  internalPort: number;
  externalPort: number;
  bindAddress: string;
  protocol?: string;
  status: AppInstanceStatus;
  error?: string;
  createdAt: number;
  updatedAt: number;
  /** Non-secret env values, keyed by var name. */
  envPublic?: Record<string, string>;
}

/** Full connection details for an installed app, including secret env. */
export interface AppCredentials {
  containerName: string;
  lxdHost: string;
  internalPort: number;
  externalPort: number;
  bindAddress: string;
  username?: string;
  password?: string;
  database?: string;
  env?: Record<string, string>;
}

/** Payload for installing an app. */
export interface AppInstallRequest {
  applicationId: string;
  name?: string;
  env?: Record<string, string>;
  externalPort?: number;
  bindAddress?: string;
}

/**
 * What happened to one installed copy when its app's `version` moved. Re-running
 * an install script touches a container someone is using, so the result is
 * reported back rather than left to a log.
 */
export interface AppUpgradeOutcome {
  instanceId: string;
  name: string;
  scope: AppScope;
  projectId?: string;
  /** Version the copy had recorded; absent if it predates version tracking. */
  fromVersion?: string;
  toVersion: string;
  /** Set when the re-install failed; the copy keeps its old version. */
  error?: string;
}

/** One installed copy of an uploaded package. */
export interface AppPackageInstall {
  applicationVersion?: string;
  instanceId: string;
  name: string;
  scope: AppScope;
  projectId?: string;
  status: AppInstanceStatus;
}

/**
 * One uploaded application package: a ZIP holding what an `applications/<id>/`
 * directory holds. It is stored in the server's state directory rather than in
 * its binary, so updating the server keeps every uploaded application, its
 * installed instances and their settings.
 */
export interface AppPackage {
  id: string;
  name: string;
  version?: string;
  /**
   * Scopes the packaged app declares. Uploading adds it to a server-wide
   * catalog, which is not the same as making it installable everywhere — a
   * project-only app is listed for every admin and installable only inside a
   * project.
   */
  scopes?: AppScope[];
  /**
   * Copies of this app currently installed, in every scope. Removing a package
   * has to deal with them, so the list is what turns "uninstall it everywhere
   * first" into a decision instead of a dead end.
   */
  installs?: AppPackageInstall[];
  /** Name of the archive it was uploaded from, kept for recognition. */
  filename?: string;
  size: number;
  sha256: string;
  uploadedAt: number;
  uploadedBy?: string;
  /**
   * Installed copies this upload re-provisioned because its `version` differed
   * from theirs. Empty when the version was unchanged, when nothing is
   * installed, or when the app reaches no container.
   */
  upgraded?: AppUpgradeOutcome[];
  /**
   * Why this package is not in the catalog. Set when the files are still on
   * disk but no longer load — an upload made against a different server
   * version, say — so it can be re-uploaded or removed rather than vanishing.
   */
  error?: string;
}

/** Latest installation attempt, with observed progress and a redacted log. */
export interface AppInstallRun {
  id: string;
  applicationId: string;
  scope: AppScope;
  projectId?: string;
  state: "running" | "succeeded" | "failed";
  error?: string;
  log?: string;
  progress: {
    phase: string;
    message: string;
    currentItem?: string;
    completed?: number;
    total?: number;
  };
}

/** The catalog, stored package, marketplace release and scoped copies of one app. */
export interface ApplicationDirectoryEntry {
  id: string;
  application?: AppApplication;
  instances: AppInstance[];
  pkg?: AppPackage;
  release?: MarketplaceListing;
}

export interface ApplicationDirectoryCard extends ApplicationDirectoryEntry {
  name: string;
  version?: string;
  installed: boolean;
  listed: boolean;
}
