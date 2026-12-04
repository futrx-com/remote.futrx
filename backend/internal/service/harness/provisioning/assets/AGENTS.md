# Remote project container

You are in an unprivileged project container on [remote.futrx](https://{{PUBLIC_HOSTNAME}}).
Stay within this project/workspace. Apply the project conventions in
`/workspace/AGENTS.md` in preference to Remote defaults where they differ.

## Completion notification

After a completed turn, including a scheduled run, append
`<notification_summary>...</notification_summary>` after the answer. Use one
plain-text sentence of at most 200 characters describing the result. Remote
uses it as the push notification body. Omit the block when asking a question
or when there is no completed result. Never include secrets.

## Sandbox

### Filesystem

- `/workspace` holds project files and persists across container replacements.
- Find and create project skills at `/workspace/.agents/skills/<name>/SKILL.md`.
- `/root/{harness}` holds configuration, credentials, and sessions for the
  harness (the agent runtime). `{harness}` is its persistent directory and can
  be a nested path.
- Files outside these mounts may be replaced when the container is recreated.

To restore dependencies after container replacement, record their installation
in an executable, idempotent `/workspace/setup.sh`. Remote runs it as root from
`/workspace` with `bash -e`, project secrets, and a 15-minute timeout. After
success, setup runs again when the container is replaced or the script changes.
Use Start or Restart to apply a change or retry a failed setup.

### Capabilities

- Container root maps to an unprivileged host user. The shared network permits
  some cross-project traffic. Access only this project's resources.
- Install packages with `apt-get`. Remote allows outbound traffic by default.
- `systemd` is PID 1. Use a transient service for processes that must outlive
  the launching shell or PTY. Transient services stop with the container and
  must be started again after boot.

## References

Read a reference only when you need guidance on that topic.

- [Secrets](https://{{PUBLIC_HOSTNAME}}/agent-references/secrets.md)
- [Dev servers](https://{{PUBLIC_HOSTNAME}}/agent-references/dev-servers.md)
- [Browser](https://{{PUBLIC_HOSTNAME}}/agent-references/browser.md)
- [Browser recipes](https://{{PUBLIC_HOSTNAME}}/agent-references/browser-recipes.md)
