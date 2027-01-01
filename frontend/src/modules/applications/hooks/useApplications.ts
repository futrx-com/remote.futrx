import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ApiError } from "@/core/errors/apiError.ts";
import {
  applicationsService,
  projectApplicationsService,
} from "@/modules/applications/services/applicationsService.ts";
import { API_RESPONSE_STATUS } from "@/core/constants/api.ts";
import type {
  AppCredentials,
  AppApplication,
  AppInstallRequest,
  AppInstallRun,
  AppInstance,
  AppPackage,
  AppScope,
} from "@/modules/applications/models/application.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";

/** Everything the Applications UI needs, independent of scope. */
export interface ApplicationsController {
  scope: AppScope;
  /** Set for project scope; the project these instances belong to. */
  projectId?: string;
  catalog: AppApplication[];
  catalogLoading: boolean;
  instances: AppInstance[];
  installRuns: AppInstallRun[];
  loading: boolean;
  error?: string;
  /**
   * Stored marketplace releases and private packages added to this
   * server. The catalog they extend is server-wide; only an administrator may
   * add to or remove from it.
   */
  packages: AppPackage[];
  /**
   * Failure to read the package list. Leave this unset when the server reports
   * that package management is unavailable.
   */
  packagesError?: string;
  managesPackages: boolean;
  /** Adds a marketplace release to the catalog, or updates the stored one. */
  uploadPrivate: (file: File) => Promise<AppPackage>;
  applyRelease: (id: string, version: string) => Promise<AppPackage>;
  /**
   * Removes a stored package. `uninstallInstalled` uninstalls every copy first;
   * without it a package that is still installed is refused, and the refusal
   * names where it is installed.
   */
  removePackage: (
    packageId: string,
    uninstallInstalled?: boolean,
  ) => Promise<void>;
  reload: () => Promise<void>;
  install: (req: AppInstallRequest) => Promise<void>;
  start: (appId: string) => Promise<void>;
  stop: (appId: string) => Promise<void>;
  setPort: (appId: string, port: number) => Promise<void>;
  uninstall: (appId: string) => Promise<void>;
  credentials: (appId: string) => Promise<AppCredentials>;
  /** The newest log lines of an installed FutrX app. */
  logs: (appId: string) => Promise<string>;
}

// backend bindings differ only by scope; the UI logic below is shared.
interface Bindings {
  list: () => Promise<AppInstance[]>;
  install: (req: AppInstallRequest) => Promise<AppInstallRun>;
  installations: () => Promise<AppInstallRun[]>;
  start: (appId: string) => Promise<AppInstance>;
  stop: (appId: string) => Promise<AppInstance>;
  setPort: (appId: string, port: number) => Promise<AppInstance>;
  uninstall: (appId: string) => Promise<unknown>;
  credentials: (appId: string) => Promise<AppCredentials>;
  /** Only project copies have a FutrX app. */
  logs?: (appId: string) => Promise<{ logs: string }>;
}

/**
 * Notified once this controller has established what is installed — after a
 * load as well as after an install, uninstall, or package change. The consumer
 * that matters is the extension host: it holds derived state, the `ui/`
 * modules it has loaded, and a change made anywhere else reaches it through no
 * other signal.
 */
type ApplicationsSettled = () => void;

interface CoreOptions {
  scope: AppScope;
  enabled: boolean;
  /**
   * Whether this caller can manage marketplace packages. Adding or removing
   * releases changes the catalog for every project and requires server
   * administrator access.
   */
  managesPackages: boolean;
  bindings: Bindings | null;
  onApplicationsSettled?: ApplicationsSettled;
  projectId?: string;
}

function useApplicationsCore({
  scope,
  enabled,
  managesPackages,
  bindings,
  onApplicationsSettled,
  projectId,
}: CoreOptions): ApplicationsController {
  const [catalog, setCatalog] = useState<AppApplication[]>([]);
  const [catalogLoading, setCatalogLoading] = useState(false);
  const [instances, setInstances] = useState<AppInstance[]>([]);
  const [installRuns, setInstallRuns] = useState<AppInstallRun[]>([]);
  const runsRef = useRef<AppInstallRun[]>([]);
  const bindingsRef = useRef(bindings);
  const reloadSequence = useRef(0);
  bindingsRef.current = bindings;
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | undefined>();
  const [packages, setPackages] = useState<AppPackage[]>([]);
  const [packagesError, setPackagesError] = useState<string | undefined>();
  // Held in a ref so every operation below keeps one stable identity: the load
  // effect calls this too, and a caller passing a fresh closure per render
  // would otherwise turn that effect into a loop.
  const settledRef = useRef(onApplicationsSettled);
  settledRef.current = onApplicationsSettled;
  const notifySettled = useCallback(() => settledRef.current?.(), []);

  const reload = useCallback(async () => {
    if (!enabled || !bindings || bindingsRef.current !== bindings) return;
    const sequence = ++reloadSequence.current;
    setLoading(true);
    setError(undefined);
    try {
      // Reading run status may recover an interrupted instance after restart.
      // Read instances afterwards so the catalog's Retry state agrees with it.
      const runs = await bindings.installations();
      const data = await bindings.list();
      if (
        bindingsRef.current !== bindings ||
        sequence !== reloadSequence.current
      )
        return;
      const completed = runs.some(
        (run) =>
          run.state !== "running" &&
          runsRef.current.some(
            (previous) =>
              previous.id === run.id && previous.state === "running",
          ),
      );
      setInstances(data ?? []);
      runsRef.current = runs;
      setInstallRuns(runs);
      if (completed) notifySettled();
    } catch (err) {
      if (
        bindingsRef.current === bindings &&
        sequence === reloadSequence.current
      )
        setError((err as Error).message);
    } finally {
      if (
        bindingsRef.current === bindings &&
        sequence === reloadSequence.current
      )
        setLoading(false);
    }
  }, [enabled, bindings, notifySettled]);

  const hasRunningInstall = installRuns.some((run) => run.state === "running");
  useEffect(() => {
    if (!enabled || !hasRunningInstall) return;
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      await reload();
      if (!stopped) timer = setTimeout(() => void poll(), 1000);
    };
    timer = setTimeout(() => void poll(), 1000);
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [enabled, hasRunningInstall, reload]);

  const loadCatalog = useCallback(async () => {
    if (!enabled) return;
    setCatalogLoading(true);
    try {
      const data = await applicationsService.catalog();
      setCatalog(data ?? []);
    } catch {
      // Catalog failures surface via the empty grid; instance errors are shown.
    } finally {
      setCatalogLoading(false);
    }
  }, [enabled]);

  const loadPackages = useCallback(async () => {
    if (!enabled || !managesPackages) return;
    try {
      const data = await applicationsService.packages();
      setPackages(data ?? []);
      setPackagesError(undefined);
    } catch (err) {
      // A 503 indicates unavailable package management. Surface other failures
      // so an administrator can distinguish a failed listing from an empty
      // store.
      setPackages([]);
      setPackagesError(
        packageStoreAbsent(err) ? undefined : (err as Error).message,
      );
    }
  }, [enabled, managesPackages]);

  useEffect(() => {
    let cancelled = false;
    if (!enabled) return;
    void (async () => {
      await Promise.all([loadCatalog(), reload(), loadPackages()]);
      if (cancelled) return;
      // Opening a surface reconciles the extension host, not just changing
      // something on it. A change made anywhere else — another tab, another
      // administrator, a server that restarted without the application — reaches
      // this tab through no other path, and without this the surface can list
      // no installed apps while still rendering an uninstalled one's panel.
      notifySettled();
    })();
    return () => {
      cancelled = true;
    };
  }, [enabled, loadCatalog, reload, loadPackages, notifySettled]);

  // Adding a release and removing a package both change what the catalog
  // holds, so both end by reloading it — the new card has to appear without a
  // page refresh, and a removed one has to stop offering an install that would
  // now fail.
  const removePackage = useCallback(
    async (packageId: string, uninstallInstalled = false) => {
      await applicationsService.removePackage(packageId, uninstallInstalled);
      // A cascade uninstalls copies too, so the installed list is as stale as
      // the catalog afterwards.
      await Promise.all([loadCatalog(), loadPackages(), reload()]);
      notifySettled();
    },
    [loadCatalog, loadPackages, reload, notifySettled],
  );

  const upsert = useCallback((inst: AppInstance) => {
    setInstances((current) => {
      const next = [...current];
      const i = next.findIndex((x) => x.id === inst.id);
      if (i >= 0) next[i] = inst;
      else next.push(inst);
      return next;
    });
  }, []);

  const install = useCallback(
    async (req: AppInstallRequest) => {
      if (!bindings) return;
      try {
        const run = await bindings.install(req);
        if (bindingsRef.current !== bindings) return;
        reloadSequence.current++;
        runsRef.current = [
          ...runsRef.current.filter(
            (previous) => previous.applicationId !== run.applicationId,
          ),
          run,
        ];
        setInstallRuns(runsRef.current);
      } finally {
        // Accepted attempts start background work. Reconcile any prior failed
        // row now; polling reconciles its final state and global project copies.
        await reload();
        notifySettled();
      }
    },
    [bindings, notifySettled, reload],
  );

  const start = useCallback(
    async (appId: string) => {
      if (!bindings) return;
      upsert(await bindings.start(appId));
      notifySettled();
    },
    [bindings, upsert, notifySettled],
  );

  const stop = useCallback(
    async (appId: string) => {
      if (!bindings) return;
      try {
        upsert(await bindings.stop(appId));
      } catch (error) {
        // A FutrX app is closed even when its server could not be stopped.
        await reload();
        throw error;
      } finally {
        notifySettled();
      }
    },
    [bindings, upsert, notifySettled, reload],
  );

  const setPort = useCallback(
    async (appId: string, port: number) => {
      if (!bindings) return;
      upsert(await bindings.setPort(appId, port));
    },
    [bindings, upsert],
  );

  const uninstall = useCallback(
    async (appId: string) => {
      if (!bindings) return;
      try {
        await bindings.uninstall(appId);
        setInstances((current) => current.filter((x) => x.id !== appId));
      } catch (error) {
        // A FutrX app is closed even when it could not be removed.
        await reload();
        throw error;
      } finally {
        notifySettled();
      }
    },
    [bindings, notifySettled, reload],
  );

  const credentials = useCallback(
    (appId: string) => {
      if (!bindings)
        return Promise.reject(new Error("applications unavailable"));
      return bindings.credentials(appId);
    },
    [bindings],
  );

  const logs = useCallback(
    async (appId: string) => {
      if (!bindings?.logs) throw new Error("This application has no log.");
      return (await bindings.logs(appId)).logs;
    },
    [bindings],
  );

  return {
    scope,
    projectId,
    catalog,
    catalogLoading,
    instances,
    installRuns,
    loading,
    error,
    packages,
    packagesError,
    managesPackages,
    uploadPrivate: async (file: File) => {
      const result = await applicationsService.uploadPrivate(file);
      await Promise.all([loadCatalog(), loadPackages(), reload()]);
      notifySettled();
      return result;
    },
    applyRelease: async (id: string, version: string) => {
      const result = await applicationsService.applyRelease(id, version);
      await Promise.all([loadCatalog(), loadPackages(), reload()]);
      notifySettled();
      return result;
    },
    removePackage,
    reload,
    install,
    start,
    stop,
    setPort,
    uninstall,
    credentials,
    logs,
  };
}

/**
 * Whether the server simply has no package store, rather than having failed to
 * answer. It is the one reason an empty list is the truth.
 */
function packageStoreAbsent(err: unknown): boolean {
  return (
    err instanceof ApiError &&
    err.status === API_RESPONSE_STATUS.serviceUnavailable
  );
}

/** Global (server-wide) applications; admin-only. */
export function useGlobalApplications({
  enabled,
  managesPackages,
  onApplicationsSettled,
}: {
  enabled: boolean;
  managesPackages: boolean;
  onApplicationsSettled?: ApplicationsSettled;
}): ApplicationsController {
  const bindings = useMemo<Bindings>(
    () => ({
      list: applicationsService.listGlobal,
      install: applicationsService.install,
      installations: applicationsService.installations,
      start: applicationsService.start,
      stop: applicationsService.stop,
      setPort: applicationsService.setPort,
      uninstall: applicationsService.uninstall,
      credentials: applicationsService.credentials,
    }),
    [],
  );
  return useApplicationsCore({
    scope: "global",
    enabled,
    managesPackages,
    bindings,
    onApplicationsSettled,
  });
}

/** Applications scoped to a single project. */
export function useProjectApplications({
  project,
  enabled,
  managesPackages,
  onApplicationsSettled,
}: {
  project: ProjectMeta | null;
  enabled: boolean;
  managesPackages: boolean;
  onApplicationsSettled?: ApplicationsSettled;
}): ApplicationsController {
  const id = project?.id ?? null;
  const bindings = useMemo<Bindings | null>(
    () =>
      id
        ? {
            list: () => projectApplicationsService.listApplications(id),
            install: (req) =>
              projectApplicationsService.installApplication(id, req),
            installations: () =>
              projectApplicationsService.applicationInstallations(id),
            start: (appId) =>
              projectApplicationsService.startApplication(id, appId),
            stop: (appId) =>
              projectApplicationsService.stopApplication(id, appId),
            setPort: (appId, port) =>
              projectApplicationsService.setApplicationPort(id, appId, port),
            uninstall: (appId) =>
              projectApplicationsService.uninstallApplication(id, appId),
            credentials: (appId) =>
              projectApplicationsService.applicationCredentials(id, appId),
            logs: (appId) =>
              projectApplicationsService.applicationLogs(id, appId),
          }
        : null,
    [id],
  );
  return useApplicationsCore({
    scope: "project",
    enabled: enabled && !!id,
    managesPackages,
    bindings,
    onApplicationsSettled,
    projectId: id ?? undefined,
  });
}
