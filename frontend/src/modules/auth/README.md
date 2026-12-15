# auth

Owns the Remote session, first-run setup, sign-in, two-factor challenges, recovery codes, and Google sign-in settings.

## State

[`AuthProvider`](state/memory/AuthProvider.tsx) combines the server session from [`useAuth`](hooks/useAuth.ts) with the harness registry and publishes the gate state through [`AuthContext`](state/memory/AuthContext.ts). [`AuthGate`](ui/web/AuthGate.tsx) renders setup, sign-in, or waiting screens and loads the workspace once the gate opens.

## Interfaces

Read the session and gate through [`useAuthContext`](hooks/useAuthContext.ts), which exposes the implementation in [auth state](state/memory/useAuthContext.ts). Session and account security requests go through [`authApi.ts`](transport/http/authApi.ts) and [`securityApi.ts`](transport/http/securityApi.ts).

[User documentation](../../../../docs/02-user-guide/01-first-run-and-sign-in.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.

## Expo sign-in

Run `npm run dev:mobile -- auth --web` from `frontend/` to preview the
first-visit tour and sign-in form. Enter the server hostname or HTTPS origin
in **Remote URL**. The app remembers the selected origin and tour completion
on the device. `EXPO_PUBLIC_REMOTE_URL` supplies an optional initial value.

Continue reads `/auth/me` and displays the server's enabled sign-in methods
inside Expo. Native clients contact the server directly. For a different
origin, the Expo web preview relays session checks, password sign-in and
two-factor requests through Metro's `/remote-auth` endpoint. The relay
accepts public HTTPS destinations and scopes its HTTP-only cookies to each
server. If the preview resolves a Remote hostname to a private address,
set `REMOTE_MOBILE_TRUSTED_ORIGIN` on the Metro server to the exact HTTPS
origin, including any nonstandard port and omitting the trailing slash.
A static web export needs the relay on its host for cross-origin
sign-in. Google sign-in opens a separate browser tab and keeps its session there.

### Sign in with Apple

On the Remote server, set `REMOTE_APPLE_CLIENT_ID` to the Apple Services ID and
`REMOTE_APPLE_CLIENT_SECRET` to its signed Apple client-secret JWT. Register
the server's HTTPS domain and its `/auth/apple/callback` URL with Apple. The
Expo app shows Apple sign-in once the connected server advertises support.

Invite the email address Apple will share with Remote. If the user chooses
Hide My Email, invite the Apple relay address. Administrator accounts use
their local password. Expo displays a pairing code for the browser step
and resumes the session in the app, including any required second factor.
