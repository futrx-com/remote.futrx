import { useCallback, useEffect, useMemo, useState } from "react";
import { harnessAuthService } from "@/modules/harnesses/services/harnessAuthService.ts";
import type {
  AgentAuthLoginSnapshot,
  AgentAuthProvider,
  HarnessAuthRegistryState,
} from "@/core/models/auth.ts";
import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService.ts";

export function useHarnessAuthRegistry(
  enabled: boolean,
): HarnessAuthRegistryState {
  ////////////////
  // Local State
  ////////////////
  const [providers, setProviders] = useState<AgentAuthProvider[]>([]);
  const [loading, setLoading] = useState(false);
  const [savedRevision, assignmentsSaved] = useState(0);
  const [checked, setChecked] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [starting, setStarting] = useState<Record<string, boolean>>({});
  const [actionErrors, setActionErrors] = useState<Record<string, string>>({});

  ////////////////
  // Handlers
  ////////////////
  // Every writer below reaches state through a setState updater, never through
  // the closure, so none of them can go stale and none needs dependencies.
  const setProviderStarting = useCallback(
    (provider: string, value: boolean) => {
      setStarting((current) => ({ ...current, [provider]: value }));
    },
    [],
  );

  const setProviderError = useCallback((provider: string, value: string) => {
    setActionErrors((current) => ({ ...current, [provider]: value }));
  }, []);

  const updateLogin = useCallback(
    (provider: string, login: AgentAuthLoginSnapshot, replace = false) => {
      setProviders((current) => {
        const entry = current.find(
          (candidate) => candidate.provider === provider,
        );
        if (!entry) return current;
        return harnessAuthRegistryService.updateProvider(current, provider, {
          ...entry.status,
          login: replace ? login : { ...entry.status.login, ...login },
        });
      });
    },
    [],
  );

  const runAction = useCallback(
    async (provider: string, action: () => Promise<void>) => {
      setProviderStarting(provider, true);
      setProviderError(provider, "");
      try {
        await action();
        return true;
      } catch (caught) {
        setProviderError(provider, (caught as Error).message);
        return false;
      } finally {
        setProviderStarting(provider, false);
      }
    },
    [setProviderStarting, setProviderError],
  );

  const startCodeLogin = useCallback(
    async (provider: string) => {
      await runAction(provider, async () => {
        const result = await harnessAuthService.startCodeLogin(provider);
        updateLogin(provider, {
          active: true,
          url: result.url,
          awaitingCode: true,
        });
      });
    },
    [runAction, updateLogin],
  );

  const submitCode = useCallback(
    async (provider: string, code: string) => {
      await runAction(provider, async () => {
        const { login } = await harnessAuthService.submitCode(provider, code);
        // The next prompt also arrives over the status socket. Use the
        // response so a reconnect cannot leave the user waiting for it.
        if (login) updateLogin(provider, login, true);
      });
    },
    [runAction, updateLogin],
  );

  const cancelCodeLogin = useCallback(
    async (provider: string) => {
      await runAction(provider, async () => {
        await harnessAuthService.cancelCodeLogin(provider);
        updateLogin(provider, { active: false }, true);
      });
    },
    [runAction, updateLogin],
  );

  const startDeviceLogin = useCallback(
    async (provider: string) => {
      await runAction(provider, async () => {
        updateLogin(
          provider,
          await harnessAuthService.startDeviceLogin(provider),
          true,
        );
      });
    },
    [runAction, updateLogin],
  );

  const saveAPIKey = useCallback(
    async (
      provider: string,
      apiKey: string,
      label?: string,
      accountId?: string,
    ) =>
      runAction(provider, async () => {
        const status = await harnessAuthService.saveAPIKey(
          provider,
          apiKey,
          label,
          accountId,
        );
        setProviders((current) =>
          harnessAuthRegistryService.updateProvider(current, provider, status),
        );
      }),
    [runAction],
  );

  const deleteAPIKey = useCallback(
    async (provider: string) =>
      runAction(provider, async () => {
        const status = await harnessAuthService.deleteAPIKey(provider);
        setProviders((current) =>
          harnessAuthRegistryService.updateProvider(current, provider, status),
        );
      }),
    [runAction],
  );

  const applyStatus = useCallback(
    (provider: string, status: AgentAuthProvider["status"]) => {
      setProviders((current) =>
        harnessAuthRegistryService.updateProvider(current, provider, status),
      );
    },
    [],
  );

  const submitPlan = useCallback(
    async (provider: string, promptId: string, number: number) => {
      await runAction(provider, async () => {
        applyStatus(
          provider,
          await harnessAuthService.submitPlan(provider, promptId, number),
        );
      });
    },
    [applyStatus, runAction],
  );

  const importAccount = useCallback(
    async (provider: string, label: string) =>
      runAction(provider, async () => {
        applyStatus(
          provider,
          await harnessAuthService.importAccount(provider, label),
        );
      }),
    [runAction, applyStatus],
  );

  const startAccountLogin = useCallback(
    async (provider: string, label: string, accountId?: string) =>
      runAction(provider, async () => {
        updateLogin(
          provider,
          await harnessAuthService.startAccountLogin(
            provider,
            label,
            accountId,
          ),
          true,
        );
      }),
    [runAction, updateLogin],
  );

  const activateAccount = useCallback(
    async (provider: string, accountId: string) =>
      runAction(provider, async () => {
        applyStatus(
          provider,
          await harnessAuthService.activateAccount(provider, accountId),
        );
      }),
    [runAction, applyStatus],
  );

  const deleteAccount = useCallback(
    async (provider: string, accountId: string) =>
      runAction(provider, async () => {
        applyStatus(
          provider,
          await harnessAuthService.deleteAccount(provider, accountId),
        );
      }),
    [runAction, applyStatus],
  );

  ////////////////
  // Effects
  ////////////////
  useEffect(() => {
    if (!enabled) {
      setProviders([]);
      assignmentsSaved(0);
      setLoading(false);
      setChecked(false);
      setError(null);
      setStarting({});
      setActionErrors({});
      return;
    }

    let cancelled = false;
    setLoading(true);
    harnessAuthService
      .fetchCatalog()
      .then((catalog) => {
        if (cancelled) return;
        setProviders(catalog.providers);
        setError(null);
        setChecked(true);
        setLoading(false);
      })
      .catch((caught) => {
        if (cancelled) return;
        setError((caught as Error).message);
        setChecked(true);
        setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [enabled]);

  // A local save should update the picker immediately. Other users
  // learn the revision from a watched provider, even for a new pairing.
  const newest = Math.max(
    savedRevision,
    ...providers.map((entry) => entry.status.assignmentRevision ?? 0),
  );
  const stale = providers.some(
    (entry) =>
      entry.status.accounts && (entry.status.assignmentRevision ?? 0) < newest,
  );
  useEffect(() => {
    if (!enabled || !stale) return;
    let cancelled = false;
    harnessAuthService
      .fetchCatalog()
      .then((catalog) => {
        if (!cancelled) {
          setProviders(catalog.providers);
          setError(null);
        }
      })
      .catch((caught) => {
        if (!cancelled) setError((caught as Error).message);
      });
    return () => {
      cancelled = true;
    };
  }, [enabled, newest, stale]);

  // Live status for each managed login. A paired harness without a saved
  // key has none to watch, so it opens no socket until it gets one.
  const watched = useMemo(
    () => harnessAuthRegistryService.watchedProviders(providers).join("\n"),
    [providers],
  );
  useEffect(() => {
    if (!enabled || !watched) return;
    let cancelled = false;
    const subscriptions = watched.split("\n").map((provider) =>
      harnessAuthService.subscribe(provider, (status) => {
        if (cancelled) return;
        setProviders((current) =>
          harnessAuthRegistryService.updateProvider(current, provider, status),
        );
      }),
    );
    return () => {
      cancelled = true;
      for (const unsubscribe of subscriptions) unsubscribe();
    };
  }, [enabled, watched]);

  return useMemo(
    () => ({
      providers,
      loading,
      checked,
      gateReady: harnessAuthRegistryService.gateReady(providers),
      assignmentsSaved,
      error,
      starting,
      actionErrors,
      startCodeLogin,
      submitCode,
      submitPlan,
      cancelCodeLogin,
      startDeviceLogin,
      saveAPIKey,
      deleteAPIKey,
      importAccount,
      startAccountLogin,
      activateAccount,
      deleteAccount,
    }),
    [
      providers,
      loading,
      checked,
      error,
      starting,
      actionErrors,
      startCodeLogin,
      submitCode,
      submitPlan,
      cancelCodeLogin,
      startDeviceLogin,
      saveAPIKey,
      deleteAPIKey,
      importAccount,
      startAccountLogin,
      activateAccount,
      deleteAccount,
    ],
  );
}
