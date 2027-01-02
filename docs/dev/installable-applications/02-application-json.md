# application.json

This page lists every field of `application.json`, the app manifest, and the rules Remote checks when it loads one.

## Example

A project app with a web service and a backend:

```json
{
  "id": "team-wiki",
  "name": "Team Wiki",
  "version": "1.2.0",
  "icon": "ui/assets/logo.svg",
  "scopes": ["project"],
  "env": [
    { "key": "WIKI_PASSWORD", "label": "Admin password", "secret": true, "generate": "password" }
  ],
  "install": "infra/install.sh",
  "uninstall": "infra/uninstall.sh",
  "service": {
    "name": "team-wiki",
    "command": ["/usr/local/bin/team-wiki", "serve", "--port", "{{internalPort}}"],
    "user": "team-wiki",
    "environment": [{ "key": "WIKI_PASSWORD_B64", "fromEnv": "WIKI_PASSWORD", "encoding": "base64" }]
  },
  "port": { "internal": 8420 },
  "healthcheck": { "command": "/usr/local/bin/team-wiki health --port {{internalPort}}" },
  "web": { "port": 8420, "subdomain": "wiki" },
  "backend": { "timeoutMs": 10000, "agentTools": true },
  "permissions": [
    { "action": "publish", "description": "Publish pages", "scope": "project", "baseline": "project-member" }
  ]
}
```

`{{internalPort}}` becomes the internal port.

## Top-level fields

`id`, `name`, `version` and `scopes` are required.

| Field | Type | Meaning |
|---|---|---|
| `id` | string | Permanent ID, matching the directory name. |
| `name` | string | Display name. |
| `version` | string | Release version. Changing it re-provisions installed copies. |
| `scopes` | string[] | `project`, `global` or both. |
| `description` | string | One line for the catalog. |
| `category` | string | Free text, such as `database`. |
| `icon` | string | Built-in key or a path in `ui/`. See [Icons](03-ui-extensions.md#icons). |
| `globallyInstalledInsideContainers` | bool | Default `true`: a global install adds a copy to every project. `false`: one copy in a dedicated container. |
| `base` | string | Image of that container. Default `ubuntu:24.04`. |
| `env` | object[] | [Install settings](#settings). |
| `install` | string | Install script. Default `infra/install.sh` if present. |
| `preinstall` | string | Script that runs first on every install. |
| `uninstall` | string | [Cleanup script](#uninstall). |
| `service` | object | systemd service Remote writes and controls: `name`, `command`, `user`, `group`, `restart`, `restartSec`, `environment`, `hardening`. |
| `port` | object | `internal` container port, `defaultExternal` host port, `protocol` (`tcp` or `udp`), `bindAddress` (default `127.0.0.1`). |
| `healthcheck` | object | `command` that reports readiness. |
| `connection` | object | Maps `env` keys to the connection details shown. |
| `futrxApp` | object | [Ships a web app](#futrx-apps) built from the FutrX app template. Use `{}`. |
| `web` | object | [Web route](#web-routes) for a service you run yourself. |
| `socket` | object | `port` that receives browser WebSockets through Remote. |
| `ui` | object | Overrides `entry`, `styles` and `views`. Defaults: `scripts/main.js`, `style/*.css`, `views/*.html`. |
| `backend` | object | [Backend options](#backend-options). |
| `hostTools` | object[] | [Programs for the Remote host](#host-tools). |
| `publishers`, `subscriptions` | object[] | Events. See [Agents and events](05-agents-and-events.md). |
| `permissions` | object[] | [Actions administrators grant](#permissions). |

## Capabilities

Remote infers what an app does from its files:

- `ui/`: loads the browser extension.
- `backend/main.go`: runs a host backend for each installed copy.
- `backend/container/`: installs its commands in the container's `/usr/local/bin`.
- `infra/install.sh` or `service`: provisions the container.
- `port.internal`: forwards a host port.
- `futrx-app/` with `"futrxApp": {}`: runs a web app for each project copy.
- `skills/<name>/SKILL.md`: publishes the skill to the project. The manifest doesn't list skills.

A published app needs a program: a host backend, a container command or a FutrX app.

## Backend options

- `access`: `registered` (default, any signed-in user) or `admin`.
- `timeoutMs`: limit per call. Default `15000`, at most `300000`.
- `background`: restart the backend after a server restart or crash.
- `agentTurns`: let the backend start and read agent turns.
- `agentTools`: let agents call the backend.
- `projectDirectory`: opt into [project chat and member lookups](04-backends.md#project-chat-and-member-lookups) on individual backend calls.
- Set `secrets` to `true` for the [project secrets SDK](04-backends.md#project-secrets). Use project scope and declare `project-use`. The same host handles calls from an extension and its packaged FutrX app.
- Set `mail` to `true` for [protected mail operations](04-backends.md#protected-mail) during a signed-in user's request. This requires project scope and the `project-use` action. Agent tools can read mail and archive with permission. Only interactive requests may send or move a message to Trash.

Boolean options default to `false`. See [Backends](04-backends.md).

## Settings

Each `env` entry is a field in the install dialog. Install scripts and the host backend receive the values. A `service` gets them only through `service.environment`, base64 encoded.

- `key`: variable name. `label`: field label.
- `required`: refuse an empty value.
- `secret`: hide the value in installed-app details.
- `default`: value for an empty field.
- `defaultFile`: UTF-8 file in `infra/`, up to 128 KiB, used as the default.
- `format`: `json` shows a multiline editor that accepts one JSON object.
- `generate`: `password` fills an empty field with a strong password.

## Host tools

```json
"hostTools": [{
  "name": "restic",
  "version": "0.18.0",
  "downloads": {
    "amd64": { "url": "https://example.com/restic.bz2", "sha256": "<hex digest>", "compression": "bzip2" }
  }
}]
```

Remote downloads the file for the host's architecture and checks its SHA-256. `compression` is empty, `gzip` or `bzip2`. `versionArgs` (default `["version"]`) checks that the tool runs.

## FutrX apps

```json
"futrxApp": {}
```

Your app gets its own address and an **Open app** button. The source is in `futrx-app/`, and [Backends](04-backends.md#futrx-apps) explains how it runs. It needs `project` in `scopes` and can't be combined with `web`.

Both fields are optional. Set them only to keep an address people already use.

- `subdomain`: lowercase DNS label without `--`. Default: made from the app ID.
- `port`: from 1024 to 65535. Default: a free port in each project.

An install fails if another app in the project already uses the chosen subdomain or port. Remove `futrxApp` to turn the web app off in the next version. You can keep the source, and the data and address return if you add the field again.

## Web routes

`web` serves a project copy's service at `https://<subdomain>--<project-slug>.<public-host>/`. It needs `project` in `scopes`, a `service` and a `port` from 1024 to 65535. `subdomain` is a lowercase DNS label without `--`. See [Backends](04-backends.md).

## Uninstall

`uninstall` names a script in `infra/`. It runs in the project container after the service stops. Uninstalling a dedicated global copy deletes its container instead. Ship one with every install script.

## Permissions

Each entry is registered as `app.<id>.<action>`. Declare up to 16.

- `action`: lowercase letters, digits and single hyphens.
- `description`: required, up to 200 characters.
- `scope`: `project` (needs the `project` scope) or `platform` (needs `global`).
- `baseline`: access when nothing is assigned: `none` (default), `admin`, `authenticated` or `project-member`.

The reserved actions `project-use` and `platform-use` gate the whole installation. Your backend checks other actions with `Request.Caller.Can("publish")`.

## Validation rules

- One JSON object, at most 256 KiB. Unknown fields and duplicate keys fail.
- `id`: 1 to 64 lowercase letters, digits and dashes, starting with a letter or digit. `docs` is reserved. With `permissions`, the ID must start with a letter, have no `--` and not end with `-`.
- `version` is not empty. The marketplace requires a new `MAJOR.MINOR.PATCH` for each release.
- Script paths and `defaultFile` point to existing files in `infra/`.
- `port`, `healthcheck`, `hostTools`, `preinstall` and `uninstall` need a container part. `healthcheck` needs `port.internal`.
- `service.command` starts with an absolute path.
- `backend`, `publishers` and `subscriptions` need `backend/main.go`. Publisher names can't start with `remote` or `applications`.
- The root holds only the files `application.json` and `README.md` and the folders `backend/`, `futrx-app/`, `infra/`, `ui/`, `skills/`, `tests/` and `docs/`.
