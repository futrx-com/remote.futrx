# auth

Owns the Remote session, first-run setup, sign-in, two-factor challenges, recovery codes, and Google sign-in settings.

## State

[`AuthProvider`](state/memory/web/AuthProvider.web.tsx) combines the server session from [`useAuth`](hooks/web/useAuth.web.ts) with the harness registry and publishes the gate state through [`AuthContext`](state/memory/web/AuthContext.web.ts). [`AuthGate`](ui/web/AuthGate.web.tsx) renders setup, sign-in, or waiting screens and loads the workspace once the gate opens.

## Interfaces

Read the session and gate through [`useAuthContext`](hooks/web/useAuthContext.web.ts), which exposes the implementation in [auth state](state/memory/web/useAuthContext.web.ts). Session and account security requests go through [`authApi.ts`](transport/http/web/authApi.web.ts) and [`securityApi.ts`](transport/http/web/securityApi.web.ts).

[User documentation](../../../../docs/02-user-guide/01-first-run-and-sign-in.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.

## Expo sign-in

Run `npm run dev:mobile` from `frontend/`. The Expo app starts
at the same server selector. Enter an HTTPS origin or a link to a chat
(`/chats/<id>`). The device remembers the origin. Set
`EXPO_PUBLIC_REMOTE_URL` to prefill the address on first use.

The React Native workspace uses the Remote API, workspace socket and
chat socket. On iOS and Android, requests go directly to the chosen host.
Password sign-in, two-factor verification and Apple pairing use the device
cookie jar. Google OAuth opens the system browser and does not transfer its
session to the app.

To preview the same screens with React Native Web, run these commands
from `frontend/` with your own HTTPS origin. The preview server relays API
requests and WebSockets to that one origin, isolating its session cookies
from the preview host. Use HTTPS or localhost for the preview.

```sh
export EXPO_PUBLIC_REMOTE_URL=https://remote.example.com
npm run build:mobile -- --platform web
npm run preview --workspace @remote.futrx/mobile
```

### Sign in with Apple

On the Remote server, set `REMOTE_APPLE_CLIENT_ID` to the Apple Services ID and
`REMOTE_APPLE_CLIENT_SECRET` to its signed Apple client-secret JWT. Register
the server's HTTPS domain and its `/auth/apple/callback` URL with Apple. The
Expo app shows Apple sign-in once the connected server advertises support.

Invite the email address Apple will share with Remote. If the user chooses
Hide My Email, invite the Apple relay address. Administrator accounts use
their local password. Expo displays a pairing code for the browser step
and resumes the session in the app, including any required second factor.
