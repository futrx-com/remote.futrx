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
 * Access and timeout settings for the verified host executable. The browser
 * receives these settings through the catalog.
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
 * The API uses `uploaded` for removable packages in the server store, including
 * marketplace releases. `builtin` identifies a base catalog entry.
 */
type AppApplicationSource = "builtin" | "uploaded";

/** One catalog entry loaded from applications/<id>/application.json. */
export interface DeveloperStatus {
  enabled: boolean;
  target: string;
  legacy?: string[];
}

export interface AppApplication {
  private?: boolean;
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
   * Whether the application needs a container for provisioning or services.
   */
  needsContainer?: boolean;
  container?: { commands?: string[]; buildVersion: string };
  skills?: string[];
  needsPort?: boolean;
  scopes: AppScope[];
  port: AppPort;
  env?: AppEnvVar[];
  service?: AppApplicationService;
  /** Project HTTP service; /apps/<slug>/<application-id>/ launches its isolated app origin. */
  web?: { port: number; subdomain?: string };
  /** Set when the application has a FutrX app, which Remote runs and opens. */
  futrxApp?: { port?: number; subdomain?: string; build?: string };
  /** Optional script that removes application-owned packages and files on uninstall. */
  uninstall?: string;
  /** Set when the application ships a `ui/` extension. */
  ui?: AppApplicationUI;
  /** Set when the release includes a verified `bin/host` executable. */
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
  containerBuildVersion?: string;
  managedSkills?: boolean;
  /** The FutrX app's address. Without a build, this version has no FutrX app. */
  futrxApp?: { port: number; subdomain: string; build?: string };
  /** Final address of a running FutrX app this caller may open. */
  launchUrl?: string;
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

/** One installed copy of a stored package. */
export interface AppPackageInstall {
  applicationVersion?: string;
  instanceId: string;
  name: string;
  scope: AppScope;
  projectId?: string;
  status: AppInstanceStatus;
}

/**
 * A stored marketplace package, its archive metadata and the status of
 * installed copies. The server verifies each release before adding it to the
 * catalog.
 */
export interface AppPackage {
  private?: boolean;
  id: string;
  name: string;
  version?: string;
  /**
   * Scopes in which administrators can install this package. The package list
   * itself is server-wide.
   */
  scopes?: AppScope[];
  /**
   * Copies of this app currently installed, in every scope. Removing a package
   * has to deal with them, so the list is what turns "uninstall it everywhere
   * first" into a decision instead of a dead end.
   */
  installs?: AppPackageInstall[];
  /** Archive label recorded when the package was added. */
  filename?: string;
  size: number;
  sha256: string;
  uploadedAt: number;
  uploadedBy?: string;
  /**
   * Per-instance results from reprovisioning outdated container installations.
   * Stopped copies wait for their next start.
   */
  upgraded?: AppUpgradeOutcome[];
  /**
   * Why the stored package failed to load. Administrators can still see and
   * remove the package.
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
