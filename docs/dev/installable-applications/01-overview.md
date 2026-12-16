# 01 — Overview

## What the catalog is

The catalog is a directory of subdirectories. Each subdirectory is one
installable application:

```
applications/
  docs/              ← this documentation (reserved name, not an application)
  mysql/
    README.md                application documentation
    application.json         metadata and capability configuration
    infra/
      install.sh              provisioner, run inside a container
    backend/
      main.go                 host entry point and composition root
      api/                    importable request-handling package
        api.go
      lifecycle/              importable host package for backend events
        events.go
      container/              Go programs built inside the target container
        main.go                one program named after the application, or:
        cmd/my-agent/main.go   an explicitly named program
    ui/                       browser extension
      scripts/main.js
      style/
      views/
      assets/
    skills/                   skills published to target projects
      example/SKILL.md
  postgresql/
  redis/
  ui-playground/       fixture: extension only, no container
  ui-sandbox/          fixture: extension only, no container
  backend-playground/  fixture: Go backend plus the UI that calls it
```

The only regular files at an application root are `README.md` and
`application.json`. Everything executable or distributable is grouped by
capability: custom provisioning in `infra/`, a host entry point at
`backend/main.go`, importable host packages in child directories such as
`backend/api/` and `backend/lifecycle/`, container code in
`backend/container/`, browser code and assets in `ui/`, and project skills in
`skills/`. The `backend/` root is the required executable package; a child
package does not create another process or capability. Remote generates one
host module from the composition root and its imported child packages and
excludes `backend/container/`. The former `backend/api/` executable layout is
accepted only for compatibility with older stored packages. Under
`backend/container/`, `cmd/` is optional: use a root `main.go` for one binary
named after the application ID, or `cmd/<binary>/` for explicitly named or
multiple binaries. Once a `cmd/*` program exists, Remote builds the discovered
command packages rather than the root as an executable.

Remote ships no applications. They are published from
[futrx-com/remote-applications](https://github.com/futrx-com/remote-applications)
under `applications/<first letter>/<id>/`, and an administrator adds one to a
server from **Settings → Applications → Marketplace**. Releases land
in the package store under `$DATA_DIR`, which has the same `applications/<id>/`
shape.
[`catalog.go`](../../../backend/internal/modules/applications/service/catalog.go)
validates and serves that store, together with the `applications/` directory
compiled into the binary with `//go:embed applications` in
[`catalog.go`](../../../catalog.go). That embedded directory is intentionally
empty; it remains because the marketplace builds and tests each application
inside it, and because a local or QA build compiles in whatever a developer
puts there to try before release. There is no loose runtime source directory, and no package is loaded
without the same catalog validation. See
[16 — Application packages](16-uploaded-packages.md) and the
[security model](13-security-model.md).

Adding an application to a server requires **no code changes**. The registry
validates the release as it is stored, and the new app appears in the
Applications tab.

## One application, composable capabilities

```
                              application.json
            /                       |                    |             \
 infra/install.sh    backend/{main.go,api/,lifecycle/}  backend/container/  ui/  skills/
         |                       |                       |              |          |
 custom provisioning    one host process          container programs browser   projects
```

There are no application types and `application.json` has no `type` field.
Remote discovers capabilities from the package itself, and each capability is
optional and independent:

| Capability | Declared by | What Remote does |
|---|---|---|
| Infrastructure | `infra/install.sh`, an `install` path inside `infra/`, `backend/container/`, or a manifest `service` | Provisions software in a container |
| Network exposure | infrastructure plus `port.internal` | Allocates a host port and adds an LXD proxy device |
| Backend | `backend/main.go`; optional imported child packages such as `backend/api/` and `backend/lifecycle/` | Generates one host module, builds its root, and runs one backend process |
| Background backend | `backend.background: true` | Restores running backend processes after server restarts and child crashes |
| Agent execution | `backend.agentTurns: true` | Binds installation-scoped `Start`, `Read`, and `Forget` controls |
| Agent tools | `backend.agentTools: true` | Lets eligible agent turns call the application's backend with trusted caller and turn context |
| Backend event lifecycle | manifest `publishers` / `subscriptions` plus `backend/main.go`; business event behavior conventionally lives in `backend/lifecycle/` | Builds a core-owned runtime from the manifest, validates emissions, and routes matching events |
| UI | `ui/` | Loads the browser extension |
| Skills | `skills/*/SKILL.md` | Publishes skills to the target project |

An application may provide one capability or combine all of them. Adding or
removing a capability means changing its folder or manifest declaration. The
three agent/background flags are independent and default to `false`; a backend
can expose tools without starting turns, or start turns without exposing tools.

| Application | Infrastructure | Backend | UI | Skills | Result |
|---|---|---|---|---|---|
| `postgresql` | yes | no | no | no | provisions a database |
| `mysql` | yes | no | yes | no | provisions a database and adds a Connect action |
| `ui-playground` | no | no | yes | no | extends only the browser UI |
| `backend-playground` | no | yes | yes | no | runs a host backend and exposes its actions in the UI |
| `scheduled-tasks` | yes | yes | yes | yes | owns scheduling and uses the shared agent runtime to execute work |

The layout supplies these capabilities directly — see
[03 — Application capabilities](03-application-capabilities.md). `backend/` is covered in full by
[15 — Application backends](15-application-backends.md), including its optional
[event contract](18-application-events.md).

## Applications and agents

An application backend can call `Runtime.AgentTurns.Start` to submit a prompt
to an existing chat, `Read` to poll its status, result, and transcript, and
`Forget` after saving the result in application state. Each request belongs to
one installation and uses a persistent request ID so retries can reconnect to
accepted work. The turn uses the chat's selected provider, model, and settings.
Remote checks the captured owner's current authority and the installation's
project scope before executing or returning results.

In the other direction, an agent can call the application's own backend routes
through `/agent-api/applications/<application-id>/<path>`. Remote supplies a
temporary bearer grant and stamps the caller and `Request.Agent`. The
application decides which actions that context permits. An application-started
turn can use only its own installation's tools.

This supports schedulers, build monitors, and other workflows through one
contract. The application owns when to run, its job state, retries, and what
counts as completion. The applications service owns execution authority,
receipts, tool grants, and background process recovery; the existing prompt
service and provider integrations execute the turn. See
[25 — Application agent runtime](25-application-agent-runtime.md) for the API,
limits, and restart behavior.

## The moving parts

```mermaid
flowchart TB
    subgraph Frontend["frontend/src"]
        FE_Section["modules/applications/ui/web/ApplicationsSection.tsx"]
        FE_Catalog["modules/applications/ui/web/ApplicationCatalog.tsx"]
        FE_Installed["modules/applications/ui/web/InstalledApplications.tsx"]
        FE_Packages["modules/applications/ui/web/ApplicationPackages.tsx"]
        FE_Hook["modules/applications/hooks/useApplications.ts"]
        FE_Api["modules/applications/transport/http/applicationsApi.ts<br/>modules/applications/transport/http/projectApplicationsApi.ts"]
        FE_ExtHost["modules/applications/state/memory/extensionHost.ts"]
        FE_ExtBackend["modules/applications/transport/http/extensionBackend.ts"]
    end

    subgraph HTTP["transport/http/handlers — routes, authorization, JSON"]
        H_Main["transport/handler.go"]
        H_UI["transport/ui.go"]
        H_Backend["transport/backend.go"]
        H_Packages["transport/handler.go (packages)"]
    end

    subgraph Service["internal/modules/applications/service — policy"]
        S_Service["service.go / install.go<br/>lifecycle.go / upgrade.go"]
        S_UIExt["ui_extensions.go"]
        S_Backend["backend.go"]
        S_Packages["packages.go"]
    end

    subgraph Integration["internal/modules/applications — the catalog and lxc"]
        I_Registry["service/catalog.go<br/>validates the catalog, serves ui/ assets and host backend source"]
        I_RegParts["service/ui_assets.go / backend_source.go<br/>skills.go / manifest.go"]
        I_Payload["service/infra_payload.go<br/>stages infra/payload.tar.gz into the install script"]
        I_Installer["integration/containerinstall<br/>lxc launch, infra/install.sh, systemd, proxy device"]
        I_Allocator["integration/hostports — a free host port"]
        I_Packages["storage/package_store.go — stored release packages"]
    end

    subgraph Support["Supporting packages"]
        P_ApplicationHost["integration/backendhost<br/>builds the backend root with child packages, runs it over go-plugin"]
        P_FileApps["internal/modules/applications/storage<br/>global.json, projects/{id}.json"]
        P_HostTools["integration/hosttools<br/>checksum-pinned host binaries"]
    end

    subgraph Catalog["$DATA_DIR/app-packages/applications/ — marketplace releases"]
        C_Hello["hello-remote/<br/>the worked example: infra + service/port + host tool + backend + ui + skill"]
    end

    FE_Section --> FE_Catalog
    FE_Section --> FE_Installed
    FE_Section --> FE_Packages
    FE_Catalog --> FE_Hook
    FE_Installed --> FE_Hook
    FE_Packages --> FE_Hook
    FE_Hook --> FE_Api
    FE_ExtHost --> FE_Api
    FE_Api --> H_Main
    FE_Api --> H_UI
    FE_Api --> H_Packages
    FE_ExtBackend --> H_Backend

    H_Main --> S_Service
    H_UI --> S_UIExt
    H_Backend --> S_Backend
    H_Packages --> S_Packages

    S_Service --> I_Registry
    S_Service --> I_Installer
    S_Service --> I_Allocator
    S_Service --> P_FileApps
    S_UIExt --> I_Registry
    S_Backend --> P_ApplicationHost
    S_Packages --> I_Packages

    I_Registry --> I_RegParts
    I_Registry --> I_Payload
    I_Registry -. package store .-> C_Hello
    I_Installer --> P_HostTools
    I_Packages -. stored packages join the catalog .-> I_Registry
    P_ApplicationHost -. reads backend host source, excluding container/ .-> I_Registry
```

Every arrow out of the service layer crosses an interface it declares itself:
`internal/modules/applications/service/service.go` names `Registry`, `Installer`, `BackendHost`,
`Store` and `PortAllocator`, and the packages on the right implement them. That
is what keeps the domain testable without LXD, a Go toolchain, or a disk.

### Backend

| Layer | File | Responsibility |
|---|---|---|
| service | `internal/modules/applications/service/catalog.go` | loads and validates the embedded catalog and the stored packages; serves `ui/` assets and the host backend tree while excluding `backend/container/` |
| integration | `internal/modules/applications/integration/containerinstall/installer.go` | everything `lxc`-facing: containers, install scripts, proxy devices |
| integration | `applications/` | everything toolchain- and process-facing: generating a module for the backend root and its child host packages, compiling `.`, running it, and forwarding calls |
| contract | `pkg/applications` | the types and interface a backend is written against |
| service | `internal/modules/applications/service/service.go` | policy: install, lifecycle, which extensions a caller may load |
| service | `internal/modules/applications/service/backend.go` | policy: who may call a backend, and when |
| transport | `internal/modules/applications/transport/handler.go` | routes, authorization, JSON |
| transport | `internal/modules/applications/transport/backend.go` | forwarding a request to a backend and its answer back |

The layering is strict: transport → service → integration. A handler never
runs `lxc` and never launches a process; the registry never decides who may see
what. `pkg/applications` sits outside the layering on purpose: it is the public
contract, so it depends on nothing but the standard library.

### How an extension reaches the browser

The [extension host](../../../frontend/src/modules/applications/state/memory/web/extensionHost.web.ts)
fetches the list of extensions available to the signed-in user, loads their
CSS, and imports their entry modules. The
[extension API](../../../frontend/src/modules/applications/state/memory/web/extensionApi.web.ts)
gives each module its `remote` object, which it uses to register contributions
and call its application's backend.

The [extension store](../../../frontend/src/modules/applications/state/memory/web/extensionStore.web.ts)
keeps track of what each extension registered. When the chat header or another
part of the app opens a [slot](../../../frontend/src/modules/applications/ui/web/ExtensionSlot.web.tsx),
it adds the matching buttons or other controls to the DOM.
The [slot reference](05-slots.md) lists the available locations.
Drawer contributions open alongside chat and remember their width.

## What installing does

An install crosses every layer above and provisions only the capabilities the
application carries. An application without `infra/install.sh` works on a host
with no container runtime at all.

```mermaid
sequenceDiagram
    actor User
    participant UI as ApplicationCatalog.tsx
    participant API as transport/handler.go
    participant Svc as internal/modules/applications/service
    participant Reg as applications.Registry
    participant Store as internal/modules/applications/storage
    participant Host as applications
    participant Proj as project service
    participant Inst as applications.Installer
    participant LXD as LXD

    User->>UI: Install
    UI->>API: POST /api/applications<br/>or /api/projects/{id}/applications
    API->>Svc: Install(request)
    Svc->>Reg: the application, and its install script
    Reg-->>Svc: Application + script bytes (payload already staged)
    Svc->>Svc: resolve env — defaults, generated secrets, required fields

    alt application has infrastructure
        alt project scope
            Svc->>Proj: container name, and ready it
        else global scope, dedicated container
            Svc->>Svc: name a dedicated container
        end
        opt port.internal is declared
            Svc->>Svc: allocate a free host port, from defaultExternal up
        end
        Svc->>Store: persist as installing — a crash here stays recoverable
        Inst->>LXD: launch the dedicated container (global instance only)
        Inst->>LXD: build/provision, materialize the manifest service, then run its healthcheck
        opt port.internal is declared
            Inst->>LXD: add the proxy device that maps the host port
        end
    else no infrastructure
        Note over Svc,LXD: no container, no port, no proxy device
    end

    opt application has backend/
        Svc->>Host: Ensure — compile if stale, then start the process
    end
    Note over Svc,Host: UI and skills need no provisioning;<br/>they become available from the running instance
    Svc->>Store: persist as running

    Svc-->>API: the instance
    API-->>UI: 200 — it appears under Installed
```

## How an extension reaches the screen

```
1. User installs an application        POST /api/applications
                                 (or /api/projects/{id}/applications)
                                          |
2. SPA re-syncs                  GET /api/applications/ui
                                 → [{ application, global, projectIds }]
                                          |
3. Host injects stylesheets      <link href="/api/applications/catalog/
                                          <id>/ui/style/*.css">
                                          |
4. Host imports the entry        import("/api/applications/catalog/
                                          <id>/ui/scripts/main.js")
                                          |
5. Entry module registers        remote.ui.addIconButton(slot, {...})
                                          |
6. A slot renders it             <ExtensionSlot name="chat.header.actions" />
                                 → contributions filtered by scope + `when`
                                 → each draws into its own <div>
                                          |
7. It calls its own backend      remote.backend.call("health")
                                 → /api/applications/<instance>/backend/health
                                 → the application's compiled Go backend
```

Steps 2–6 repeat whenever the installed set changes — install, uninstall,
start, or stop — so a contributed button appears and disappears without a page
reload.

## Three gates, in order

An extension has to pass all three before anything of it appears:

1. **It must be in the catalog.** Marketplace releases join the registry
   from the package store on disk.
2. **The user must have installed it**, and the instance must be *running*.
   Being in the catalog puts nothing on anyone's screen. See
   [12 — HTTP API](12-http-api.md) for `GET /api/applications/ui`.
3. **The surface must be in scope.** A globally installed extension renders
   everywhere; one installed in a project renders only inside that project.
   See [08 — Scoping and visibility](08-scoping-and-visibility.md).

Gate 1 is an administrator's decision. Gate 2 is enforced by the backend. Gate 3 is
enforced by the frontend registry, per contribution, on every render.

## Design decisions worth knowing

**Slots are a closed set.** An extension cannot render anywhere it likes. A
slot is a promise about where something draws and what context it receives, and
that promise is what survives refactors of the surrounding UI. Adding a slot is
a deliberate change to the SPA. See [05 — Slots](05-slots.md).

**Contributions are plain DOM.** An extension gets an `HTMLElement` and draws
into it however it likes. It never touches the component tree, so extension
code is ordinary JavaScript rather than Preact, and a throwing extension cannot
break the render of the surface around it.

**Failure is always local.** A broken entry module, a throwing predicate, a
throwing click handler, a missing view — each is caught and logged, and costs
that one extension its own UI. Everything else keeps working.

**The catalog fails loudly.** A malformed `application.json`, a `ui` block naming a
file that does not exist, or a port without infrastructure — all of
these fail `NewCatalog()`, which means the build and the tests fail. A broken
application never reaches a browser as a 404.
