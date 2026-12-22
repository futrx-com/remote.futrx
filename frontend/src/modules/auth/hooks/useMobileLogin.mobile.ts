import { ApiError } from "@/core/errors/apiError";
import {
  request,
  serverOrigin,
} from "@/core/services/mobileRemoteService.mobile";
import { localAuthService } from "@/modules/auth/services/authService";
import type { SettingsTab } from "@/core/models/routes";
import { usePersistentStorage } from "@/core/hooks/usePersistentStorage";
import { useEffect, useState } from "react";
import { Linking } from "react-native";
import { localAuthFormState } from "@/modules/auth/services/localAuthFormState";
import { usePendingTwoFactorChallenge } from "@/modules/auth/hooks/usePendingTwoFactorChallenge";

const introKey = "remote.intro.complete";
const originKey = "remote.server.origin";

function parseServer(value: string) {
  const input = value.trim();
  if (!input || /[\\?#@\s]/.test(input)) return null;
  try {
    const url = new URL(input.includes("://") ? input : "https://" + input);
    if (
      url.protocol !== "https:" ||
      (url.pathname !== "/" &&
        !/^\/chats\/[0-9a-f]{4,32}\/?$/.test(url.pathname)) ||
      url.username ||
      url.password
    )
      return null;
    return url;
  } catch {
    return null;
  }
}

function authRequest(origin: string, path: string, body?: object) {
  return request<{
    authenticated?: boolean;
    twoFactorRequired?: boolean;
    pending?: boolean;
    adminEmail?: string;
    localAdminConfigured?: boolean;
    googleOAuthEnabled?: boolean;
    appleOAuthEnabled?: boolean;
    id?: string;
    secret?: string;
    code?: string;
  }>(origin, path, path === "/auth/me" ? "GET" : "POST", body);
}

export function useMobileLogin(tab?: SettingsTab) {
  const storage = usePersistentStorage();
  const [restoring, setRestoring] = useState(false);
  const [intro, setIntro] = useState<boolean | null>(null);
  const [remoteUrl, setRemoteUrl] = useState(
    process.env.EXPO_PUBLIC_REMOTE_URL ?? "",
  );
  useEffect(() => {
    let active = true;
    Promise.all([storage.getItem(introKey), storage.getItem(originKey)])
      .then(([intro, origin]) => {
        if (!active) return;
        const saved = origin && parseServer(origin);
        if (saved) {
          setRemoteUrl(saved.origin);
          setRestoring(true);
          void run(() => connect(saved)).finally(() => setRestoring(false));
        }
        setIntro(intro !== "true");
      })
      .catch(() => {
        if (active) setIntro(true);
      });
    return () => {
      active = false;
    };
  }, []);
  const serverUrl = parseServer(remoteUrl);
  const origin = serverUrl?.origin;
  const workspaceUrl =
    serverUrl &&
    new URL(tab ? "/settings/" + tab : serverUrl.pathname, serverUrl.origin)
      .href;
  const [methods, setMethods] = useState<{
    password: boolean;
    google: boolean;
    apple: boolean;
  } | null>(null);

  function selectedServer() {
    if (!origin)
      throw new Error(
        "Enter an HTTPS server address, such as https://remote.example.com.",
      );
    return origin;
  }

  async function rememberServer(server: string) {
    await storage.setItem(originKey, server).catch(() => {});
  }

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [signedIn, setSignedIn] = useState(false);
  const [error, setError] = useState("");
  const twoFactor = usePendingTwoFactorChallenge({
    initiallyPending: false,
    onVerified: async () => {
      twoFactor.setCode("");
      setSignedIn(true);
    },
  });

  const [appleAttempt, setAppleAttempt] = useState<{
    origin: string;
    id: string;
    secret: string;
    code: string;
  } | null>(null);
  useEffect(() => {
    if (!appleAttempt) return;
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      if (!appleAttempt) return;
      try {
        const { origin, id, secret } = appleAttempt;
        const result = await authRequest(origin, "/auth/apple/poll", {
          id,
          secret,
        });
        if (!active) return;
        if (result?.pending) {
          timer = setTimeout(poll, 1800);
          return;
        }
        setAppleAttempt(null);
        if (result?.twoFactorRequired) twoFactor.begin();
        else if (result?.authenticated) setSignedIn(true);
        else setError("Apple sign-in did not start a session.");
      } catch (cause) {
        if (!active) return;
        setAppleAttempt(null);
        setError(
          cause instanceof Error ? cause.message : "Apple sign-in failed.",
        );
      }
    }
    timer = setTimeout(poll, 1800);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [appleAttempt]);

  async function run(action: () => Promise<void>) {
    if (submitting) return;
    setSubmitting(true);
    setError("");
    try {
      await action();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Sign-in failed.");
    } finally {
      setSubmitting(false);
    }
  }

  async function connect(serverUrl: URL) {
    const server = serverUrl.origin;
    const session = await authRequest(server, "/auth/me");
    if (typeof session?.authenticated !== "boolean")
      throw new Error(
        "Check the Remote URL. This server did not return a Remote session.",
      );
    if (
      !session.authenticated &&
      !session.localAdminConfigured &&
      !session.googleOAuthEnabled &&
      !session.appleOAuthEnabled
    )
      throw new Error(
        "Finish setting up this Remote server before signing in.",
      );
    await rememberServer(server);
    setRemoteUrl(serverUrl.pathname === "/" ? server : serverUrl.href);
    setEmail(
      session.localAdminConfigured && typeof session.adminEmail === "string"
        ? session.adminEmail.trim()
        : "",
    );
    setMethods({
      password: !!session.localAdminConfigured,
      google: !!session.googleOAuthEnabled,
      apple: !!session.appleOAuthEnabled,
    });
    setSignedIn(session.authenticated);
  }

  return {
    restoring,
    intro,
    workspaceUrl,
    disconnect(loggedOut = false) {
      if (loggedOut) {
        void storage.removeItem(originKey).catch(() => {});
        setRemoteUrl(process.env.EXPO_PUBLIC_REMOTE_URL ?? "");
        setMethods(null);
      }
      setSignedIn(false);
      setEmail("");
      setPassword("");
      twoFactor.reset();
      setError("");
    },
    finishIntro() {
      setIntro(false);
      void storage.setItem(introKey, "true").catch(() => {});
    },
    remoteUrl,
    methods,
    connect: () =>
      run(async () => {
        if (!serverUrl)
          throw new Error(
            "Enter an HTTPS server address, such as https://remote.example.com.",
          );
        await connect(serverUrl);
      }),
    changeServer(value: string) {
      setRemoteUrl(value);
      setMethods(null);
      setAppleAttempt(null);
      setError("");
      setEmail("");
      setPassword("");
      twoFactor.reset();
    },
    email,
    setEmail,
    password,
    setPassword,
    code: twoFactor.code,
    setCode: twoFactor.setCode,
    pending: twoFactor.pending,
    submitting: submitting || twoFactor.submitting,
    signedIn,
    error: error || (twoFactor.error ?? ""),
    signIn: () =>
      run(async () => {
        const server = selectedServer();
        const input = localAuthFormState.prepareSubmission({
          mode: "login",
          email,
          password,
          confirmation: "",
        });
        if (!input.valid) throw new Error(input.error);
        if (!password) throw new Error("Password is required.");
        // The shared services talk to whichever server was last chosen.
        serverOrigin.set(server);
        const result = await localAuthService
          .login(input.email, password)
          .catch((cause) => {
            if (cause instanceof ApiError && cause.status === 401) {
              throw new Error(
                "Sign-in failed. Check the administrator email and local password for this Remote server.",
              );
            }
            throw cause;
          });
        await rememberServer(server);
        setPassword("");
        if (result.twoFactorRequired) twoFactor.begin();
        else if (result.session?.authenticated) setSignedIn(true);
        else throw new Error("The server did not start a session.");
      }),
    verify: () => twoFactor.submit(),
    cancel: twoFactor.cancel,
    appleURL: appleAttempt
      ? appleAttempt.origin +
        "/auth/apple/login?attempt=" +
        encodeURIComponent(appleAttempt.id)
      : null,
    appleCode: appleAttempt?.code,
    cancelApple: () => setAppleAttempt(null),
    signInWithApple: () =>
      run(async () => {
        const origin = selectedServer();
        serverOrigin.set(origin);
        const result = await authRequest(origin, "/auth/apple/start");
        if (
          typeof result?.id !== "string" ||
          typeof result?.secret !== "string" ||
          typeof result?.code !== "string"
        )
          throw new Error("The server did not start Apple sign-in.");
        setAppleAttempt({
          origin,
          id: result.id,
          secret: result.secret,
          code: result.code,
        });
      }),
    signInWithGoogle: () =>
      run(async () => {
        const server = selectedServer();
        const url = server + "/auth/google/login";
        await Linking.openURL(url);
      }),
  };
}
