import AsyncStorage from "@react-native-async-storage/async-storage";
import { useEffect, useState } from "react";
import { Linking, Platform } from "react-native";
import { localAuthFormState } from "../services/localAuthFormState";

const introKey = "remote.intro.complete";
const originKey = "remote.server.origin";

function parseOrigin(value: string) {
  const input = value.trim();
  if (!input || /[\\?#@\s]/.test(input)) return null;
  try {
    const url = new URL(input.includes("://") ? input : "https://" + input);
    if (
      url.protocol !== "https:" ||
      url.pathname !== "/" ||
      url.username ||
      url.password
    )
      return null;
    return url.origin;
  } catch {
    return null;
  }
}

class AuthRequestError extends Error {
  constructor(
    public readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

async function authRequest(origin: string, path: string, body?: object) {
  const relay = Platform.OS === "web" && origin !== window.location.origin;
  const payload = relay ? { origin, path, body } : body;
  const response = await fetch(relay ? "/remote-auth" : origin + path, {
    redirect: "error",
    method: !relay && path === "/auth/me" ? "GET" : "POST",
    credentials: "include",
    headers: payload ? { "Content-Type": "application/json" } : undefined,
    body: JSON.stringify(payload),
  });
  const result = await response.json().catch(() => null);
  if (!response.ok) {
    throw new AuthRequestError(
      response.status,
      result?.error || "Sign-in failed.",
    );
  }
  return result;
}

export function useMobileLogin() {
  const [intro, setIntro] = useState<boolean | null>(null);
  const [remoteUrl, setRemoteUrl] = useState(
    process.env.EXPO_PUBLIC_REMOTE_URL ?? "",
  );
  useEffect(() => {
    let active = true;
    AsyncStorage.multiGet([introKey, originKey])
      .then((entries) => {
        if (!active) return;
        const saved = new Map(entries);
        if (saved.get(originKey)) setRemoteUrl(saved.get(originKey)!);
        setIntro(saved.get(introKey) !== "true");
      })
      .catch(() => {
        if (active) setIntro(true);
      });
    return () => {
      active = false;
    };
  }, []);
  const origin = parseOrigin(remoteUrl);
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
    await AsyncStorage.setItem(originKey, server).catch(() => {});
  }

  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [code, setCode] = useState("");
  const [pending, setPending] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [signedIn, setSignedIn] = useState(false);
  const [error, setError] = useState("");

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
        if (result?.twoFactorRequired) setPending(true);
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

  return {
    intro,
    finishIntro() {
      setIntro(false);
      void AsyncStorage.setItem(introKey, "true").catch(() => {});
    },
    remoteUrl,
    methods,
    connect: () =>
      run(async () => {
        const server = selectedServer();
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
        setRemoteUrl(server);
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
      }),
    changeServer(value: string) {
      setRemoteUrl(value);
      setMethods(null);
      setAppleAttempt(null);
      setError("");
      setEmail("");
      setPassword("");
      setCode("");
    },
    email,
    setEmail,
    password,
    setPassword,
    code,
    setCode,
    pending,
    submitting,
    signedIn,
    error,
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
        const result = await authRequest(server, "/auth/local/login", {
          email: input.email,
          password,
        }).catch((cause) => {
          if (cause instanceof AuthRequestError && cause.status === 401) {
            throw new Error(
              "Sign-in failed. Check the administrator email and local password for this Remote server.",
            );
          }
          throw cause;
        });
        await rememberServer(server);
        setPassword("");
        if (result?.twoFactorRequired) setPending(true);
        else if (result?.authenticated) setSignedIn(true);
        else throw new Error("The server did not start a session.");
      }),
    verify: () =>
      run(async () => {
        if (!code.trim()) throw new Error("Code is required.");
        const result = await authRequest(selectedServer(), "/auth/2fa/verify", {
          code: code.trim(),
        });
        if (!result?.authenticated)
          throw new Error("The server did not start a session.");
        setCode("");
        setPending(false);
        setSignedIn(true);
      }),
    cancel: () =>
      run(async () => {
        await authRequest(selectedServer(), "/auth/2fa/cancel");
        setCode("");
        setPending(false);
      }),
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
        if (Platform.OS === "web")
          window.open(url, "_blank", "noopener,noreferrer");
        else await Linking.openURL(url);
      }),
  };
}
