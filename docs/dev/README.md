# Developer guide

This page maps the repository and shows where to start when you work on Remote's code.

Remote is one Go server with an embedded web app. It runs AI agent CLIs on the server and in LXD containers, one container per project. For the user's view of the same system, read [How it works](../01-overview/04-how-it-works.md).

## CLI access for installed Remote apps and Futrx apps

Using one individual subscription for multiple people can violate the provider’s terms. Before enabling access, [check the provider’s rules for account sharing and automation](agents/cli-api.md#account-sharing-and-provider-terms).

## What is in the repository

| Path | What it holds |
| --- | --- |
| [`backend/`](../../backend/) | The Go server. [`cmd/remote`](../../backend/cmd/remote/) starts it, and [`internal/modules`](../../backend/internal/modules/) holds the features. |
| [`frontend/`](../../frontend/) | The Preact and TypeScript web app. Its build is embedded in the server binary. |
| [`infra/`](../../infra/) | The install and update scripts for a host, the QA scripts, and `versions.env`, which pins the agent CLIs, Node, and Go. |
| [`applications/`](../../applications/) | An empty app catalog folder. Apps live in their own repositories. |
| [`catalog.go`](../../catalog.go) | Embeds `applications/` as the base app catalog. The repository root is a small Go module for this file. |
| [`.development/`](../../.development/) | Local setup, the architecture rules and their checks, QA workflows, and how to update pinned versions. |
| [`.github/`](../../.github/) | CI workflows, issue and pull request templates, and release scripts. |
| [`docs/`](../) | This documentation. |

## Run it locally

Follow [Local development](../../.development/setup/README.md). In short, you run the Go server from `backend/` and the Vite dev server from `frontend/`. You only need LXD to run project containers.

Before you open a pull request, run the tests and the architecture check for each part you changed. The commands are in [`.development/README.md`](../../.development/README.md). CI runs the architecture checks and comments on each problem it finds.

## Contribute

1. Find or open an issue first. No issue, no pull request.
2. Branch from `qa`, and open your pull request against `qa` with `Fixes #<number>` in the description.

[CONTRIBUTING.md](../../CONTRIBUTING.md) has the full rules and the pull request format.

## Where to go next

- [Architecture](01-architecture.md): how the backend, frontend, and host setup fit together.
- [Shared UI across web and mobile](02-shared-ui-and-mobile.md): the UI tree, how to add a mobile component, and where the work stands.
- [Desktop app](03-desktop-app.md): the Tauri shell, what a server page may ask of it, and its releases.
- [Agent integrations](agents/README.md): how Remote runs Claude Code, Codex, and other agents, and [how to add one](agents/01-adding-an-agent.md).
- [Building applications](installable-applications/README.md): add tools, panels, and backends to Remote as installable apps.
