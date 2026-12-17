# Disposable QA for one Remote application

Use the app checkout's `.development/local-development.md` and `tools/dev`.
This preview embeds one application in a temporary build of the SDK's pinned
Core. It replaces the running Remote installation, runs migrations and
restarts the service. It cannot verify signed marketplace discovery or upgrades.
Keep Core release scripts, shared QA and live package stores out of this flow.

## Before contacting a server

1. Confirm the developer explicitly requested deployment to this particular disposable machine. Ask for the DNS name, app ID, test project and expected behavior if missing. State the replacement, migration and restart impact. Agree whether to leave the preview running or uninstall and reset after tests. Never use a shared or production server.
2. Review all runtime inputs, including uncommitted changes. Host code can run with server privileges and extensions can act as the current user. Use test data only. Run `tools/check` then `tools/dev check` from the private app root. Require a verified preview for the correct ID and architecture. Fix failures before uploading.
3. Check the target against the following prerequisites. Perform authorized setup within your access. When the developer must act, ask only for the missing step, then verify the result before continuing.

| Prerequisite | What to verify or ask the developer to do |
| --- | --- |
| Dedicated Linux host | Use one disposable machine per app, same Linux CPU architecture as the build machine (amd64 or arm64), with Git, tar, npm, Go and systemd. Provide a DNS A record and working HTTPS. |
| Remote | Install [Remote](https://remote.futrx.com/) normally with default paths and a compatible Core version. Verify the default executable at `/opt/remote.futrx/backend/remote`, working LXD and a disposable project. Have the human complete administrator setup, sign-in or MFA in their browser. |
| SSH | Use dedicated root SSH access, normally port 22. Ask the human to verify the server fingerprint independently before trusting it in `~/.ssh/known_hosts`. Use `~/.ssh/id_ed25519` or an existing private key path outside the repo. Never request key contents or disable host checks. Stop on identity mismatch. |
| No store conflict | Confirm `/opt/remote.futrx/data/app-packages/applications/<id>` is absent. If present, use a fresh server. Do not remove installed packages to make the check pass. |
| Explicit opt-in | On the verified host, check `/etc/remote-app-preview`. It must contain only this app's ID. Stop on a different ID. If absent, have the authorized operator create it as root using the command below. |

On the **server**, for an app named `sample`, substitute the actual manifest ID.
Do this only when the marker is absent.

```sh
printf '%s\n' sample > /etc/remote-app-preview
```

## Deploy and exercise the app

From the **local private app clone**, replace the example DNS name. Append
the optional SSH key path as the final argument on every push and reset
when using a nondefault key.

```sh
tools/dev push dev.example.com
```

1. Wait for the build, service restart and local and public health checks. Verify the intended ID and temporary `-dev.` version. A Git push only sends commits for review. A preview push uses current files and does not change the manifest version.
2. In **Project settings → Applications → Available**, select **Install in project**. For a supported global installation use **Settings → Applications**. The preview is already in this build's catalog. Test only authorized scopes. If the human owns the session, ask them to complete the specific UI step and report the visible result.
3. Verify the actual feature, service health, backend and permission failures as applicable. Exercise commands under `/usr/local/bin`, skills in the test project and UI close/reopen where present. Stop and start the app. Check for duplicate processes or stale state. Record a harmless data sample to test retention.
4. For an update, save a meaningful change, rerun `tools/check` and `tools/dev check`, then repeat the authorized push. Each push builds a fresh temporary version. Refresh the same project and start the app if stopped. Verify the new behavior, updated commands and assets, retained data and provisioning status. No hot reload or release bump is needed.
5. On failure stop the sequence. Check SSH, marker, architecture, DNS, disk space and installation status. Inspect `systemctl status remote.futrx` and `journalctl -u remote.futrx` on the target. Redact logs, correct the cause and retry within the authorized scope. Verify what is actually running before reporting success.

## Teardown

If the user requested a running preview, leave it available and report the
host, version and remaining cleanup. Otherwise confirm any outstanding
permission for removal and reset. Explain that explicit uninstall removes
managed files even after edits and global removal deletes its container.

1. With the preview still active, start stopped test projects and uninstall every test copy. Resolve failed hooks and retry before resetting. Check managed commands, markers, services, skills and custom resources. Verify unrelated files and promised retained data. Repeat install, restart and removal to exercise retries when testing cleanup.
2. From the same app clone and SDK pin, run `tools/dev reset dev.example.com` with the same optional key. This rebuilds pinned Core without the app. It cannot restore the previous server version or reverse data migrations.
3. Verify the service and public URL again and confirm the preview is gone. Only then have the authorized operator remove the matching preview marker or dispose of the machine. Report outstanding resources or recovery work explicitly.
