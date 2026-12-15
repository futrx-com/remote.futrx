# Code Server wildcard HTTPS

Use Code Server as a worked example of giving a project app its own
HTTPS address. A member can open the same editor from a laptop or tablet
without configuring a certificate for every project.

Code Server declares `"web": { "port": 8842, "subdomain": "code" }`.
For the project `gamerhead` on `remote.example.com`, the editor opens at

```text
https://code--gamerhead.remote.example.com/?folder=%2Fworkspace
```

| What you’re opening | Hostname |
| --- | --- |
| An [installed web app](installable-applications/19-project-application-web-routes.md) | `<label>--<project>.<host>` |
| A project preview | `<slug>--<port>.dev.<host>` |

The app hostname identifies the project and app. Remote checks the session,
project membership and running installation with every request. Caddy
stores the certificate and renewal state.

## On-demand certificates, no DNS provider

Point `*.<public-host>` at the existing Remote ingress for app hostnames. Keep the separate preview DNS records.
Named application hosts get certificates the same way previews do: Caddy asks
`/internal/tls-ask` on the first request to a host and issues a certificate
for that one name over HTTP-01/TLS-ALPN. The backend admits only the canonical
`<label>--<project>` host of a running installation, so arbitrary subdomains
cannot spend ACME rate limits. Each project's Code Server host has its own
certificate; there is no shared wildcard certificate and no DNS-01 setup.

Deploy the core gateway and Caddy changes before the Code Server application.
The existing preview configuration needs no changes. Local routing tests cover
this setup with an internal CA. Preserve Caddy's normal storage.
