# Updating pinned versions

Remote pins the agent CLIs it runs, Node, and Go in one file,
[`versions.env`](../../backend/internal/modules/harness/service/provisioning/versions.env).
Follow this guide whenever you change a pin. [Provisioning and
updates](../../docs/dev/agents/README.md#the-main-pieces) explains how a
pin reaches the host, the base image, and project containers.

## What is pinned

| Pin                                              | Used by                                     | Where it applies                                                               |
| ------------------------------------------------ | ------------------------------------------- | ------------------------------------------------------------------------------ |
| `CLAUDE_CODE_VERSION`                            | Claude, every `(Claude)` pairing            | host and project containers                                                    |
| `CODEX_CLI_VERSION`                              | Codex, every `(Codex)` pairing              | host and project containers                                                    |
| `KIMI_CODE_VERSION`                              | Kimi                                        | host and project containers                                                    |
| `OPENCODE_VERSION`                               | OpenCode                                    | host and project containers                                                    |
| `PI_CODING_AGENT_VERSION`                        | Pi                                          | host and project containers                                                    |
| `DEEPSEEK_HARNESS_VERSION`                       | DeepSeek Harness                            | project containers                                                             |
| `ANTIGRAVITY_CLI_VERSION` and its two `*_SHA512` | Antigravity                                 | host and project containers                                                    |
| `NODE_MAJOR`, `NODE_MIN_VERSION`                 | the host, the base image, and every npm CLI | host, base image; CI pins its own `node-version` in `.github/workflows/ci.yml` |
| `GO_VERSION`                                     | the host toolchain                          | host; the `go` line of each `go.mod` names the same version                    |

## How to tell whether a release breaks Remote

Release notes are where to start, not the whole answer: they describe
changes for people who use the CLI by hand, not for a program that reads its
output. Remote depends on the exact commands, flags, output, and protocol of
each CLI, and those can change without a note. Check them directly:

1. **Run the difference check.** It installs the pinned and the new release
   in a scratch folder and compares what Remote uses:

   ```sh
   .development/updates/cli-diff.sh codex           # the pin against the latest release
   .development/updates/cli-diff.sh kimi 2.9.1 2.10.0
   ```

   It reports, for each CLI:
   - the Node version each release needs;
   - a diff of the help of every command Remote runs (flags, subcommands);
   - for Codex, every change in the app-server protocol that the methods
     Remote calls and handles reach (taken from the Codex integration's Go
     code, so the list stays current), and whether the `-c` overrides Remote
     passes still take effect;
   - for Claude Code, a diff of its tool input types (`sdk-tools.d.ts`);
   - for Antigravity, the SHA-512 of both release archives, ready for the pins.

   In the Codex report, `!` marks what can break Remote (a field removed,
   newly required, or of another type; a value or variant removed) and `+`
   an addition. Look up every `!` in the integration code. An addition can
   matter too when Remote has to handle it, such as a new item type.
   Paste the report into the pull request.

2. **Read the release notes** for every release in between, looking for
   renamed or removed flags, output format changes, sign-in or account
   changes, session storage changes, deprecations, and a new Node
   requirement:
   - Claude Code: <https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md>
   - Codex: <https://github.com/openai/codex/releases>
   - Kimi Code: <https://github.com/MoonshotAI/kimi-code> (`apps/kimi-code`)
   - OpenCode: <https://github.com/anomalyco/opencode/releases>
   - Pi: <https://github.com/earendil-works/pi/releases>
   - DeepSeek Harness: <https://github.com/deepseek-ai/deepseek-harness/releases>
   - Antigravity: <https://github.com/google-antigravity/antigravity-cli/releases>

3. **Run the tests.** `go test ./...` in `backend/`. The adapter tests replay
   output recorded from earlier releases, so they catch a change in Remote,
   not in the CLI; comments and fixtures that name a version (`grep -rn
"<old version>" backend/internal/modules/harness`) mark output to record
   again when the CLI changed it.

4. **Try it on QA** (below). Only a real run shows a changed event stream,
   session file, or sign-in flow.

## Update an agent CLI

1. Run the difference check and read the release notes, as above. When the
   new release needs a newer Node than `NODE_MAJOR`, update Node first, or
   pin the newest release that runs on the current one and say why in a
   comment beside the pin.
2. Change the pin in `versions.env`; for Antigravity also the two SHA-512
   values from the report.
3. Update whatever the report showed Remote depends on, and the comments
   and fixtures that describe the old release's output.
4. In `backend/`, run `go test ./...` and the architecture check.
5. Deploy to QA with the full updater from a pushed ref, `npm run
qa:update -- <ref>`: it installs the host's CLIs. `deploy-local` and
   `deploy-app` only update project containers, which install the new pin on
   their next run. A CLI pin alone never rebuilds the base image or replaces
   containers. They only move up to a newer pin, so to go back to an older
   one also run `remote-infra upgrade-workspaces` on the server.
6. On QA, with the updated CLI, check:
   - a new chat: a turn with a tool call, then a second turn (resume);
   - plan mode, and stopping a turn;
   - forking from an earlier message;
   - a handoff to another harness and back, and a compaction;
   - sign-in, or that a saved account still works, and the plan limits shown;
   - a selected skill;
   - for Claude Code or Codex, one `(Claude)` or `(Codex)` pairing as well.
7. In the commit message, name the old and new versions, what the difference
   check showed, and what you checked on QA.

## Update Node

1. Choose a Node major in long-term support, and check the `engines` of every
   npm CLI; the difference check prints them.
2. Change `NODE_MAJOR` and `NODE_MIN_VERSION` in `versions.env`, and
   `node-version` in both jobs of `.github/workflows/ci.yml`.
3. With that Node, run the frontend's `npm ci`, `npm test`, and `npm run
build`, and the backend tests.
4. Deploy with the full updater, `npm run qa:update -- <ref>`. It upgrades
   the host's Node, rebuilds the base image because its recipe changed, and
   replaces idle project containers. A container that was busy keeps its Node
   until it is replaced;
   installing Kimi there, which runs the base image recipe, also upgrades it.
5. On QA, check `node --version` on the host and in a replaced container, a
   Kimi chat, and the web app.

## Update Go

Change `GO_VERSION` in `versions.env` and the `go` line of every `go.mod`
(the repository root, `backend/`, and
`.development/guardrails/backend/architecture/`) together, run the backend
tests and the architecture check, and deploy with the full updater.

## Releasing

A pin change touches protected infrastructure paths, so it needs a minor or
major release; see [deployment and release
implications](../../docs/dev/agents/01-adding-an-agent.md).

## Automated launch flag review

On a pull request changing a CLI pin, **Harness flag review** compares the
base and proposed versions. Its Actions summary lists added and removed flag
names, including aliases, for the launch command (`codex app-server` for
Codex). The same report appears in `cli-diff.sh`. To run only that check on
Linux, use `CLI_DIFF_FLAGS_ONLY=1 bash .development/updates/cli-diff.sh claude`.

Review each change against the adapter. Declare a global manifest option only
after verifying headless support, validation, defaults and account scope.
Help output does not enumerate environment variables or protocol fields.
