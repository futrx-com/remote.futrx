# Projects and containers

Create one project for work that shares a team, files and credentials. Use
separate projects for separate clients. A chat gives you another conversation
in the same project, so it shares the files and running services with other
chats there.

Each project has its own Linux container on the server. You can start a
report on a laptop, open the same chat on a phone and let a teammate check
the results while the laptop is closed. Work continues while the server,
project and required services are running. An agent may wait for an answer.

| What you want to do | Where to start |
| --- | --- |
| Keep reports and source files through an upgrade | Save them in `/workspace`. |
| Keep tools available after a container replacement | Record their setup in [`/workspace/setup.sh`](../04-operations/09-deployment-and-operations.md#restoring-project-tools). |
| Share the work with a colleague | Review [secrets](#secrets) before changing [membership](#sharing). |
| Show one running web app to a client | Create an [expiring preview](../03-platform/06-previews-and-browser.md#public-share-links). |

## Project creation

Select **New project**, give it a unique name and wait for the status to
change to running. Remote prepares the storage and starts the container.
Open a chat inside that project before asking an agent to work on its files.

```mermaid
sequenceDiagram
    actor User
    participant API as Project API
    participant Store as Project store
    participant Access as Access store
    participant Files as Host filesystem
    participant LXD
    participant Provision as Launch provisioners

    User->>API: Create project with a name
    API->>Store: Create ID, unique slug, metadata
    API->>Access: Add creator as a member
    API->>Files: Prepare durable workspace and agent-home directories
    API->>LXD: Launch from futrx-remote-dev-base
    LXD->>LXD: Attach workspace and provider homes
    API->>Provision: Prepare agent homes, instructions and skills
    API->>Store: Mark running or error
    Store-->>User: Workspace WebSocket project update
```

The slug becomes the container name and is used in installed app and preview hostnames.
Display names are unique case-insensitively after trimming whitespace; create
and rename reject a duplicate with `409 Conflict`. Distinct display names that
normalize to the same slug receive `-2`, `-3`, and later suffixes.

## Durable and replaceable parts

```mermaid
flowchart LR
    Project["Project"] --> Meta["Project metadata"]
    Project --> Access["Membership list"]
    Project --> Secrets["Secret store"]
    Project --> Workspace["Host workspace directory"]
    Project --> Homes["Host provider agent homes"]
    Project --> Container["LXD container"]

    Workspace --> Mount["Bind-mounted at /workspace"]
    Homes --> Codex["Mounted at /root/.codex"]
    Homes --> Claude["Mounted at /root/.claude"]
    Homes --> WithClaude["Mounted at /root/.withclaude"]
    Homes --> WithCodex["Mounted at /root/.withcodex"]
    Homes --> Kimi["Mounted at /root/.kimi-code"]
    Homes --> Antigravity["Mounted at /root/.gemini/antigravity-cli"]
    Container --> RootFS["Replaceable root filesystem"]
    Container --> Tools["Agent CLIs and installed tools"]
    Container --> Processes["Agent, terminal, and app processes"]
```

Files in `/workspace` and every registered provider-state mount survive stop,
restart, container deletion during upgrades, and image replacement. Provider
homes preserve most provider-owned configuration, authentication, and session
state.
Antigravity persists only `/root/.gemini/antigravity-cli`, not the rest of
`/root/.gemini`. Claude also uses `/root/.claude.json` outside its mounted home
and relies on host credential synchronization to restore it. Ad-hoc packages or
files elsewhere in the container root filesystem do not survive container
replacement.

## Lifecycle

```mermaid
stateDiagram-v2
    [*] --> Provisioning: create
    Provisioning --> Running: launch succeeds
    Provisioning --> Error: launch fails
    Running --> Stopped: stop
    Stopped --> Running: start
    Running --> Running: restart
    Stopped --> Running: restart
    Missing --> Running: start or restart relaunches
    Error --> Running: successful start or restart
    Running --> Missing: container removed outside metadata
    Running --> [*]: admin deletes project
    Stopped --> [*]: admin deletes project
```

At backend startup, reconciliation compares stored status with actual LXD state and reapplies the default and per-project resource envelope.

## Container launch contents

Remote uses each agent’s provisioning profile to decide which tools,
instructions, skills and persistent directories a project needs. A profile
also defines how to repair a missing command and how to prepare credentials.
Only agents supporting project runs supply this configuration. The catalog
rejects an incomplete project profile at startup.

A profile can add a non-sensitive model list. For example, MiniMax (Codex)
uses this mechanism. Remote supplies the named API key for the selected run
without writing it into the list.

The reusable Ubuntu 24.04 base image contains:

- Node.js 24, Git, SSH client, `jq`, build tools, Python, and GitHub CLI.
- Claude Code, Codex, Kimi Code, and Antigravity at pinned versions. Claude
  Code and Codex with other providers' models, such as MiniMax (Claude) and
  MiniMax (Codex), reuse the pinned Claude Code and Codex CLIs with an
  isolated home per provider.

At launch, Remote prepares project files, provider directories and skill
links. Install Browser, Scheduled Tasks and other [apps](05-workspace-tools.md)
separately. A fresh terminal does not automatically inherit saved agent
logins.

Before starting a run, Remote checks the selected agent's command, prepares
its required files and credentials, and makes the chosen skills available.
A missing optional tool can leave the project running. A failed requirement
for the selected agent prevents that run and returns a preparation error.

## Start and restart behavior

```mermaid
flowchart TD
    Start["Start request or prompt needs project"] --> Ensure["Run lifecycle convergence"]
    Ensure --> State{"Container exists?"}
    State -->|"No"| Init["Initialize stopped container from base image"]
    State -->|"Yes"| Inspect["Inspect state and required mounts"]
    Init --> Attach["Attach workspace and registered provider homes"]
    Inspect --> Missing{"Any provider-home mount missing?"}
    Missing -->|"Yes"| Migrate["Recover legacy provider state, stopping the container when needed"]
    Migrate --> Attach
    Missing -->|"No"| Limits["Apply resource profile and project overrides"]
    Attach --> Limits
    Limits --> Running{"Container running?"}
    Running -->|"No"| Resume["Start or restart container"]
    Running -->|"Yes"| Verify["Verify all required mounts are active"]
    Resume --> Verify
    Verify --> Changed{"New container or mount topology changed?"}
    Changed -->|"Yes"| Provision["Run best-effort launch provisioners"]
    Changed -->|"No"| Ready["Ready for work"]
    Provision --> Recreated{"Newly recreated container?"}
    Recreated -->|"Yes"| Env["Best-effort restore project secrets"]
    Recreated -->|"No"| Ready
    Env --> Ready
```

Restart is host-driven and can recover a container whose internal processes are wedged. If the container is missing, restart delegates to the full launch path. A legacy container missing provider-home mounts may be started briefly to copy old provider state out, then stopped and reattached to the converged layout.

## Secrets

Give each project only the credentials it needs. For example, a reporting
project can use read-only access to its source data. Keep credentials out
of prompts, reports and version control. Review any script allowed to run
inside the project, including setup scripts.

**Members and agents working in the same project can read its secrets.**
Restricting access to a settings screen alone cannot protect a value that a
process needs to use. Rotate a credential at its source if access has been
shared too widely.

Project secrets are validated environment keys with an authoritative host-side store. They are also mirrored into the managed workspace `.env` file for project tools.

```mermaid
flowchart TD
    UI["Secrets UI"] --> Store["Encrypted-at-rest is not provided; file is mode 0600"]
    Store --> DotEnv["All values in generated /workspace/.env"]
    Store --> AgentExec["All values passed explicitly to agent executions"]
    Store --> LXDEnv["Single-line values in LXD environment.KEY"]
    LXDEnv --> NewExec["New terminal and other inherited processes"]
    DotEnv --> App["Project applications using dotenv"]
```

Adding or updating a secret commits the authoritative store, then attempts to write the managed `.env` file and update the container configuration. Multiline values are deliberately omitted from LXD environment configuration but are still passed to agent executions and written to `.env`. Deleting a secret removes the authoritative entry and attempts to remove each managed copy. Those propagation steps are best-effort and log rather than roll back on failure, so a stale copy can remain. Already-running processes retain their old environment until restarted.

## Sharing

Remote adds the creator as a member. By default a member can add a
registered user or remove a teammate. A non-administrator cannot remove the
last member. An administrator can recover access to any project. Custom
permissions can change who may manage members.

Before adding a teammate, agree on who edits which files. Concurrent chats
can change the same report. After removing access, review shared browser
sessions, active jobs and credentials the person could have used. See
[Authentication, users, and access](02-auth-users-and-access.md).

## Resources and inspection

The project workspace page provides:

| Control or data | Details |
| --- | --- |
| Lifecycle | Start, stop, restart, and admin-only delete |
| Resource limits | CPU, memory, and root-filesystem disk overrides; admin-only changes |
| Runtime resources | Processes, CPU time, current/peak memory, swap, and disk usage |
| Container identity | Image, type, architecture, PID, creation, and last use |
| Network | Interfaces, addresses, traffic, MAC, and MTU |
| Operating system | Distribution, kernel, uptime, CPU count, and hostname |
| Agent state | Installed versions, instructions, and credential-bundle freshness |
| Recovery | Manual network repair and automatic IPv4 repair timer |

The default profile targets 6 CPUs, 4 GiB of memory and 2,000 processes per container. Check actual limits after launch because Remote can continue if applying defaults fails. Explicit project overrides fail the launch when they cannot be applied. The optional disk override limits the container root disk only; the host bind mounts for `/workspace` and provider homes have no project quota.

## Port discovery

The backend runs `ss` inside a running container and returns non-loopback TCP listeners on allowed ports from 1024 through 65535. Each listener is reachable at its `slug--port.dev` URL, and the discovered ports feed the project sharing settings.

## Deletion

**Back up the files you need before deleting a project.** Stopping a project preserves its workspace. Deleting it removes the LXD container, project metadata, the host project root containing both workspace and agent homes, project secrets, and project access list. Chat records are stored separately; the project service does not currently cascade-delete chats that reference the deleted project.

## Code map

- Project policy: [`backend/internal/modules/project/service/service.go`](../../backend/internal/modules/project/service/service.go)
- Container lifecycle: [`backend/internal/modules/container/service/lifecycle/service.go`](../../backend/internal/modules/container/service/lifecycle/service.go)
- Project handler: [`backend/internal/modules/project/transport/handler.go`](../../backend/internal/modules/project/transport/handler.go)
- Project UI: [`frontend/src/pages/projects/settings`](../../frontend/src/pages/projects/settings)
