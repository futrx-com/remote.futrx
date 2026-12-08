# Browser automation

There are two browser modes:

- **Live Agent Browser**: use the `browser` skill for sites where the user
  logs in through the Browser pane and the agent drives that same Chromium
  session through MCP/CDP.
- **Headless utility browser**: use `/workspace/scripts/browser.mjs` for
  public URLs or sites authenticated by copied cookies.

### Headless utility browser

The platform ships a generic Playwright wrapper at
**`/workspace/scripts/browser.mjs`**. Use it to screenshot or record public /
cookie-authenticated pages:

```bash
node /workspace/scripts/browser.mjs screenshot https://app.example.com/dashboard
node /workspace/scripts/browser.mjs record     https://app.example.com/flow --duration 8000
```

Output paths print on stdout; files land in `/workspace/.browser/`. Videos are saved as WebM files.

The script reads **`/workspace/.agents/browser-auth.json`** to know which
cookie to attach for each host. To add a new site:

1. Add one entry to the JSON yourself (the file is empty by default):
   ```json
   {
     "app.example.com": {
       "cookies": [
         {
           "name": "<cookie-name>",
           "domain": "<cookie-domain>",
           "secret": "<ENV_VAR>",
           "path": "/",
           "httpOnly": true,
           "secure": true,
           "sameSite": "None"
         }
       ]
     }
   }
   ```
   `secret` is the **name** of an env-var (e.g. `LINEAR_SESSION`) — never
   put the cookie value into this file.
2. Ask the user to paste the cookie value into **Containers → Secrets**
   under the env-var name you chose. Tell them which cookie to copy:
   _DevTools → Application → Cookies → `<cookie-domain>` →
   `<cookie-name>` → copy the Value column._

**Don't type passwords or complete "Sign in with Google / Apple" flows
headlessly** — automated browsers are detected and refused. For sites that
need a real login, use the **Live Agent Browser** below: the user logs in by
hand once, then you drive that same authenticated session.

If a previously authenticated page asks for login, check the host, cookie scope,
and presence of the named secret. Request a fresh value if the session expired.

### Live Agent Browser — driving the browser the user logs into

For tasks that need a **real browser the user logs into** (social media,
dashboards, any authenticated site), use the **`browser` skill**: it gives
you `browser_*` tools wired to a live Chromium the user can watch and log
into, and carries the full playbook (reading via snapshots, the login
handoff, the write-approval policy). The user selects it for the request.
This is the only path for login flows that need passwords, 2FA, or provider
OAuth pages.

### Playwright install

If Playwright isn't installed yet, `scripts/browser.mjs` will print the
package installation instructions. If the wrapper reports a missing or mismatched
Chrome build, open the Agent Browser pane to provision it, then retry.
