# Protected secrets

A protected secret is one a project's agents can use but never read. The
module keeps the value encrypted on the host and makes the requests that need
it itself, through a gateway that knows which site the value is for and which
requests are allowed. Plain project secrets, which agents can read, belong to
the [`project`](../project/README.md) module.

## Who can use a secret

| Holder                       | Address                                                       | Works                                     |
| ---------------------------- | ------------------------------------------------------------- | ----------------------------------------- |
| An agent run                 | Random, `GrantRun`                                            | Until the run ends, for the run's user    |
| `setup.sh`                   | Signed, or the lasting one if the secret has it, `GrantSetup` | Until the script ends, 20 minutes at most |
| Terminals, services, scripts | Lasting and signed, `Environment`                             | Always, for secrets with `OutsideRuns`    |

The last two name no user, so their requests must come from an address of the
project's own container. `service/container.go` asks the container runtime
which those are. Their tokens are signed with the encryption key instead of
remembered (`service/token.go`), so they survive restarts, and an update can
make them in its own process: `cmd/upgrade-workspaces` replaces containers and
runs `setup.sh` there, over `OpenBeside`. The server cannot see such a script
end, and forgets in a restart that one did, so then the address works until its
time is up. The
[`project`](../project/README.md) module writes `Environment` to the
container's configuration and to `/workspace/.env`, beside the plain secrets.

## What a run gets

`Service.GrantRun` gives each agent run of a project one random grant, held in
memory. The agent's environment gets two variables per secret: the secret's
own name with a placeholder, and its address variable (`<NAME>_URL` unless
changed) with `<BASE_URL>/vault-gateway/<grant>/<NAME>`. A secret with a
`FETCH` or `PUSH` rule, or one that allows everything at a well-known Git host,
also gets Git `insteadOf` settings, so existing `git@host:` and `https://host/`
remotes use the gateway.

`Service.Forward` handles a request to that address:

1. The grant must be active and the request must come from this server or a
   container on it. A run's grant ends with the run, after four hours, and on a
   restart.
2. The run's user must still be registered and belong to the project. Without a
   user, the request must come from the project's container.
3. A rule must allow the method and path. Rules are relative to the site. `*`
   matches within one path part and a final `**` the rest. Paths a site might
   resolve to a parent folder are refused, and so are query parameters some
   frameworks take a method or path from, such as `_method`, unless the rule is
   `* /**`.
4. The value is added. By default (`AuthAuto`) it replaces the placeholder where
   the agent's tool put it, so nobody has to know how the site takes a login.
   Without a placeholder it goes out as a bearer token, or as the password Git
   hosts expect. Someone can also fix the place: bearer token, Basic password,
   header or URL parameter. A request that brings its own login keeps it.
5. `integration/upstream` connects over HTTPS to public addresses only and
   follows no redirect.
6. The value is removed from the answer's headers and body as it streams, plain,
   inside Base64, or escaped once or twice for JSON, URLs or HTML. An answer
   that breaks off loses its last, unchecked part. Compressed and partial answers
   are refused, because they can't be searched. Headers that would affect
   Remote's own origin are dropped.

A request in progress ends when its run ends or its secret is changed or
deleted.

With `AuthAuto` an agent chooses where the value goes, so `fillIn` in
`service/request.go` refuses every place but one login header or, for requests
that read, one login parameter. In a header such as `X-Amz-Meta-*` a site would
store the value, perhaps where everyone can read it. With text of the agent's
choice around it, a site could repeat only a part of it. And a site that passes
requests on, as scraping services and AI gateways do, could be told to send a
second copy to any address. Keep that in mind before you add a name. Such a site
can still pass on the login header itself, whatever the login method.

An agent can make some sites repeat a text it chose, so `service/redaction.go`
must never let a partly right guess show: not in what is held back, and not in
how long the search takes. Keep both independent of partial matches when you
change it.

Changing the site or how it expects the secret requires the value again.
Otherwise anyone who can edit a secret could send the stored value to a site
of their own.

## The one-time move

`Service.Start` runs when the server starts. Once per server, `service/mover.go`
moves the plain secrets of `knownServices` here and removes their readable
copies. Only secrets whose own tools read an address variable are listed, so
what uses them keeps working. A secret stays readable when `setup.sh` calls its
site directly or its address variable is taken.

It runs in the new version rather than as a script in `cmd/migrate`, and three
minutes after the start: a failed update restores the previous version, which
could not read the moved secrets.

1. The secrets to move are picked and recorded once. One that somebody adds
   later stays where it was put.
2. The project's container must reach the gateway. The gateway itself notes that
   the request arrived; what the container's tools say does not count. Secrets of
   a project that is not running wait until it is.
3. Each project moves while its other secret changes wait
   (`project.Service.MoveSecrets`), those of an update's process included, with
   the values and settings of that moment. A readable copy goes only after its
   value was read back from the vault and its placeholder is in place.

What fails is tried again every 15 minutes, for the projects it failed for.
Nothing moves while the encryption key is not the one the server knows, or does
not open every stored value.

## Storage

`<dataDir>/vault/<projectID>.json` holds the settings and the values,
encrypted with AES-256-GCM. Each value is bound to its project, name, site and
login method. The key is in `$VAULT_KEY_FILE` (`/etc/remote.futrx/vault.key`),
created with the first secret, and read for each use. Without that file the
values are lost.

`<dataDir>/vault/state.json` holds names, never values: where the gateway and the
key are, which containers still have to hear of a change, which secrets are
still to be moved, which moved ones have the value agents saw, and who closed
the notice about them. A change is recorded there before it is made, so a container
follows even if the server stops in between or LXD does not answer. Apart from
that, containers get new variables only when their addresses no longer work.

## Routes

- `GET /api/projects/{id}/vault`, `PUT` and `DELETE
/api/projects/{id}/vault/{name}`, served through the project routes, require
  `projects.secrets.manage`. No response contains a value.
- `GET /api/vault/notice` lists the moved secrets the signed-in user should
  replace, in the projects whose secrets they manage. `DELETE` closes it for
  them.
- `/vault-gateway/{grant}/{name}/...` has no session. The grant is the login,
  and browsers are refused.

Settings changes and every request other than `GET` and `HEAD` are audited each
time, and a run may make 10,000 of those. Reads are audited once per run and
secret, and refused requests up to 1,000 times per run. For a lasting address
the bounds are per day, with 100,000 changing requests.

## Limits

An agent running as root on the host, as in a chat outside a project, can read
the key and the files. An agent can use a secret with `OutsideRuns` between its
runs. A server whose containers reach it through a public address, as behind
some cloud networks, refuses their requests. A site that returns the value in a form the gateway does not know can
still reveal it, so allow only the requests an agent needs. A complete guess
shows, because it is replaced, so values must be long and random. The gateway
does not read request bodies: a site that takes `_method` from a form lets a
`POST` rule do more.
