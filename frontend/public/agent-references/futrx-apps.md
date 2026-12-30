# FutrX apps

A FutrX app is anything you serve from the project container, from a one-page report to a complete app. Remote gives its port an HTTPS preview URL.

## Choose the setup

- **A whole app the user will install or keep using (PWA):** follow the `futrx-app` skill in `/workspace/.agents/skills/futrx-app/SKILL.md`. It creates, starts and restores the app, so skip the rest of this page.
- **A page, report, dashboard or small API:** write one small Go server, as below.
- **An existing project:** keep its stack. Run its own server with the same service, checks and restore steps.

Write every new server in Go, never in Node.js, to keep memory use low. One Go program serves both the API and the frontend's static files. Keep data in `.data/` on the server, outside Git and the served folder.

Serve from the project container. Deploy to a third-party host only if the user explicitly requests it.

## Preview URL

Use `https://<slug>--<port>.dev.<installation-host>`. The slug is the `Project slug` in the project instructions, or the output of `hostname -s`. Never derive it from a display name or repository name. The installation host is the hostname of this page's URL. On `remote.example.com`, slug `demo` and port `3200` give `https://demo--3200.dev.remote.example.com`.

- **Private by default.** Give the user the preview URL. Remote requires sign-in and project access.
- **Public on request.** In project settings, open **Sharing → Public preview links**, select the listening port and a duration, and copy the generated link. Anyone with that link can view that port until it expires or the link is revoked.

## Build and start a small server

1. Choose an HTTP port from 1024 through 65535 and check it with `ss -ltnp 'sport = :3200'`. Reuse a healthy server for the same app. If another process owns the port, choose a free one.
2. Put the page in `/workspace/demo/public/` and the server in `/workspace/demo/main.go`. Bind to `0.0.0.0`. Keep databases and other private services on loopback.

   ```go
   package main

   import (
   	"log"
   	"net/http"
   )

   func main() {
   	http.Handle("/", http.FileServer(http.Dir("public")))
   	log.Fatal(http.ListenAndServe("0.0.0.0:3200", nil))
   }
   ```

3. Build it. The first two lines install Go once for the whole project, in `/workspace/.tools`. Skip them if `go version` works.

   ```bash
   set -euo pipefail
   kit=$(mktemp -d) && curl -fsS https://<installation-host>/agent-references/futrx-app.tar.gz | tar -xz -C "$kit"
   . "$kit/template/tools/toolchain.sh"
   cd /workspace/demo && go build -o server main.go
   ```

4. Start it as a named service. Pass required environment variables by name with `--setenv=NAME`.

   ```bash
   if ! systemctl is-active --quiet demo-3200.service; then
     systemd-run --unit=demo-3200 --collect --service-type=exec \
       --working-directory=/workspace/demo --property=Restart=on-failure \
       --property=RestartSec=2s /workspace/demo/server
   fi
   ```

For an existing project, replace the last path with its own command. Add the preview hostname to the framework's allowlist if required.

## Verify

```bash
systemctl is-active demo-3200.service
ss -ltnp 'sport = :3200'
curl -fsS http://127.0.0.1:3200/
journalctl -u demo-3200.service -n 30 --no-pager
```

Confirm the listener is on `0.0.0.0`, the expected route returns app content, and the unit stays active. Check that route through the preview URL too. A login redirect confirms ingress only. Give the user the preview URL, unit name, and checks performed.

## Restore or remove

- **On creation:** Add the guarded launch command, and any dependencies, to the executable `/workspace/setup.sh`. Keep one entry per server and preserve unrelated setup. Remote replays the script after an upgrade that replaces the container. A plain reboot clears the service and does not by itself replay an unchanged script.
- **On teardown:** Remove that entry, stop the unit with `systemctl stop <unit>`, and verify it has released the port. Keep dependencies used by other services.
