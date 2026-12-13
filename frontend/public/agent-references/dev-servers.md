# Dev servers

Remote gives any HTTP service running in a project container an HTTPS preview URL. Use it to show the user a report, a generated file, a dashboard, or an app under development.

- **Private by default.** Give the user the preview URL. Remote requires sign-in and project access.
- **Public on request.** In project settings, open **Sharing → Public preview links**, select the listening port and a duration, and copy the generated link. Anyone with that link can view that port until it expires or the link is revoked.

Serve the content from the project container. Deploy to a third-party host only if the user explicitly requests it.

## Find the preview URL

Use the `Project slug` supplied in the project instructions. If it is absent, use the project's preview URL or project details, or run `hostname -s` inside the project container. Remote assigns the slug as the container name, so the default guest hostname matches it. If the hostname was customized, confirm the slug in Remote. Never derive it from a display name or repository name.

Use `https://<slug>--<port>.dev.<installation-host>`. The installation host is the hostname of this reference URL. For example, on `remote.example.com`, slug `demo` and port `5173` give `https://demo--5173.dev.remote.example.com`.

## Start

1. Choose an HTTP port from 1024 through 65535. Check it with `ss -ltnp 'sport = :5173'` (replace the example port). Reuse a healthy server for the same app. If another process owns the port, choose a free one.
2. Bind the app to `0.0.0.0` on that port. Add the exact preview hostname to the framework's allowlist if required. Keep databases and other private services on loopback.
3. Start a named systemd service. Adapt this Vite example to the app's working directory, executable, and flags. Pass required environment variables by name with `--setenv=NAME`.

```bash
if ! systemctl is-active --quiet demo-dev-5173.service; then
  systemd-run --unit=demo-dev-5173 --collect --service-type=exec \
    --working-directory=/workspace/demo --property=Restart=on-failure \
    --property=RestartSec=2s \
    /usr/bin/npm run dev -- --host 0.0.0.0 --port 5173 --strictPort
fi
```

## Verify

After the launch command returns, check the unit, listener, app response, and logs from a separate shell:

```bash
systemctl is-active demo-dev-5173.service
ss -ltnp 'sport = :5173'
curl -fsS http://127.0.0.1:5173/
journalctl -u demo-dev-5173.service -n 30 --no-pager
```

Confirm the listener is on `0.0.0.0`, the expected route returns app content, and the unit stays active. Check that route through the preview URL too. A login redirect confirms ingress only. Give the user the routed HTTPS link, unit name, and checks performed.

## Restore or remove

- **On creation:** Add each new server's dependencies and guarded launch command to the executable `/workspace/setup.sh`. Keep one entry per server and preserve unrelated setup. Remote replays the script after an upgrade that replaces the container, recreating the transient service. A plain reboot clears transient units and does not by itself replay an unchanged setup script.
- **On teardown:** Remove that server's entry from `/workspace/setup.sh`, stop its unit with `systemctl stop <unit>`, and verify it has released the port. Keep dependencies used by other services.
