# Container

## Owns

The LXD container every project runs in, from its base image to the moment an agent can work in it:

- The base image (`futrx-remote-dev-base`): its install recipe, built from the agents' provisioning profiles, and the builder that launches a throwaway container, checks it has IPv4 egress, installs, and publishes it.
- The project container's lifecycle: creating it from the base image after a storage-capacity check, the durable bind mounts (`/workspace` and each agent's persistent state under `agent-home/`), migrating agent state out of an existing container the first time it becomes a mount, starting, stopping, force-restarting, deleting, and reading its state.
- The managed LXD profile every project container gets: the fleet-wide resource envelope (memory, CPU, processes, nesting) and the isolated network device.
- What a container needs for agents: their CLIs (installed, verified against pinned versions, repaired), their credentials (pushed before a run and pulled back after), runtime assets, and workspace skills (`/workspace/.agents/skills` and each agent's compatibility links).
- Reading a container: the detailed inspection the project page shows (configuration, runtime, guest OS and disks, agent CLIs, credential sync), its TCP listeners for the Browser, and its environment.
- The container user setup that runs a project's setup script, and repairing a container's network.

The project feature decides when these run and for whom; the harness feature decides what each agent needs. This feature does it on LXD.

## Packages

`service/` is split into subpackages. Each is imported by its folder name inside the feature and as `container<folder>` outside it.

| Package                 | Entry point                                                    | What it does                                                                                                                           |
| ----------------------- | -------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| `service/lifecycle`     | `Service`, `New`                                               | Converges a project to one running container with its mounts, checks capacity, starts, stops, restarts, deletes, and reports state      |
| `service/inspection`    | `Service`, `New`                                               | Assembles the container report from the probes it declares                                                                             |
| `service/credentials`   | `Service`, `New`                                               | Pushes and pulls each agent's credentials through a `Transfer`                                                                         |
| `service/cli`           | `Provisioner`, `NewProvisioner`                                | Installs, verifies, and repairs agent CLIs inside a container                                                                          |
| `service/image`         | `Builder`, `NewBuilder`, `InstallScript`                       | The base-image recipe and build workflow, and its `Progress`                                                                           |
| `service/launch`        | `Provisioner`, `NewProvisioner`                                | What runs once a new container is up: registered credentials and workspace skills                                                      |
| `service/profiles`      | `Catalog`, `NewCatalog`                                        | The immutable catalog of agent provisioning profiles the other packages read                                                           |
| `service` (the root)    | (aliases)                                                      | The project and harness types and errors the integrations use (`ContainerInspect`, `Profile`, `ErrSetupFailed`, ...), so they import only this feature |

`integration/` holds one package per outside system. Every LXD adapter runs `lxc` through a `corelxd.Runner`: `baseimage`, `cli`, `credentials`, `environment`, `inspection`, `lifecycle`, `listeners`, `network`, `resources`, `runtimeassets`, `usersetup`, and `workspace`. `hostfs` prepares the host directories a container bind-mounts and stages migrated agent state.

## Storage

None of its own. Containers, images, and the managed profile live in LXD. The host directories it prepares belong to the project: the workspace and the agents' state under the project's `agent-home/`, owned by the container's mapped user (uid 1000000).

## Routes

None. The project feature's routes and the harness reach containers through the services here.

## Configuration

`FUTRX_LAUNCH_TIMEOUT` (read by `core/config` as `Server.ContainerLaunchTimeout`) bounds launching a container. The wiring passes it in as `containerstack.Options.LaunchTimeout`. The resource envelope and the timeouts are constants of the packages that apply them.

## Depends on

- `core/lxd` for running `lxc`, publishing files into a container, and parsing `ss` addresses; `core/output` for failure output.
- The project feature: its `Meta`, `ContainerLimits`, container states, and errors, and the report types in its `service/`. `service/lifecycle`, `service/inspection`, and the `environment`, `network`, `listeners`, and `usersetup` adapters fill `projectservice.ContainerDependencies`.
- The harness feature's `service/provisioning`: agent profiles, credential and CLI specs, runtime assets, and default skills. `service/cli`, `service/credentials`, `service/lifecycle`, and the `workspace` and `runtimeassets` adapters fill `harnessprovisioning.ContainerDependencies`.
- The wiring: `cmd/internal/containerstack` builds every service and adapter over one runner and hands `ProjectDependencies` to the project service and `HarnessDependencies` to the harness. `cmd/remote`, `cmd/build-base-image`, and `cmd/upgrade-workspaces` use it.

## Tests

`tests/` covers each package through its exported API, with fake runners and runtimes for LXD and temporary directories for the host. Run them with `go test ./internal/features/container/...`.
