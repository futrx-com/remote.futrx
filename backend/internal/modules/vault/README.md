# Protected secrets

A protected secret is one a project's agents can use but never read. The
module keeps the value encrypted on the host and makes the requests that need
it itself, through a gateway that knows which site the value is for and which
requests are allowed. Plain project secrets, which agents can read, belong to
the [`project`](../project/README.md) module.

## What a run gets

`Service.GrantRun` gives each agent run of a project one random grant, held in
memory. The agent's environment gets two variables per secret: the secret's
own name with a placeholder, and its address variable (`<NAME>_URL` unless
changed) with `<BASE_URL>/vault-gateway/<grant>/<NAME>`. A secret with a
`FETCH` or `PUSH` rule also gets Git `insteadOf` settings, so existing
`git@host:` and `https://host/` remotes use the gateway.

`Service.Forward` handles a request to that address:

1. The grant must be active and the request must come from this server or a
   container on it. A grant ends with the run, after four hours, and on a restart.
2. The run's user must still be registered and belong to the project.
3. A rule must allow the method and path. Rules are relative to the site. `*`
   matches within one path part and a final `**` the rest. Paths a site might
   resolve to a parent folder are refused, and so are query parameters some
   frameworks take a method or path from, such as `_method`, unless the rule is
   `* /**`.
4. The value is added as a bearer token, Basic password, header or URL
   parameter. A request that brings its own login keeps it.
5. `integration/upstream` connects over HTTPS to public addresses only and
   follows no redirect.
6. The value is removed from the answer's headers and body as it streams, plain,
   inside Base64, or escaped once or twice for JSON, URLs or HTML. An answer
   that breaks off loses its last, unchecked part. Compressed and partial answers
   are refused, because they can't be searched. Headers that would affect
   Remote's own origin are dropped.

A request in progress ends when its run ends or its secret is changed or
deleted.

An agent can make some sites repeat a text it chose, so `service/redaction.go`
must never let a partly right guess show: not in what is held back, and not in
how long the search takes. Keep both independent of partial matches when you
change it.

Changing the site or how it expects the secret requires the value again.
Otherwise anyone who can edit a secret could send the stored value to a site
of their own.

## Storage

`<dataDir>/vault/<projectID>.json` holds the settings and the values,
encrypted with AES-256-GCM. Each value is bound to its project, name, site and
login method. The key is in `$VAULT_KEY_FILE` (`/etc/remote.futrx/vault.key`),
created with the first secret. Without that file the values are lost.

## Routes

- `GET /api/projects/{id}/vault`, `PUT` and `DELETE
  /api/projects/{id}/vault/{name}`, served through the project routes, require
  `projects.secrets.manage`. No response contains a value.
- `/vault-gateway/{grant}/{name}/...` has no session. The grant is the login,
  and browsers are refused.

Settings changes and every request other than `GET` and `HEAD` are audited each
time, and a run may make 10,000 of those. Reads are audited once per run and
secret, and refused requests up to 1,000 times per run.

## Limits

An agent running as root on the host, as in a chat outside a project, can read
the key and the files. Terminals and services outside an agent run get no
grant. A site that returns the value in a form the gateway does not know can
still reveal it, so allow only the requests an agent needs. A complete guess
shows, because it is replaced, so values must be long and random. The gateway
does not read request bodies: a site that takes `_method` from a form lets a
`POST` rule do more.
