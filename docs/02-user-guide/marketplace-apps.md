# Marketplace applications

A server administrator first adds the signed package in **Settings →
Applications → Marketplace**. For a project installation, choose **Install
in project** under **Project settings → Applications → Available**. If a
drawer is missing, check that the application is running in this project.

## Browser

Open the globe in a project chat and sign in yourself. Complete any consent
or verification steps in the drawer. An agent can then work in the same
browser while you watch and take over as needed. For a site running in the
project, use a [preview URL](06-previews.md).

The drawer streams the project browser through Remote's authenticated
relay. The agent connects to the same browser over the DevTools Protocol
inside the container.

### Browser limits

Everyone with project access shares the browser profile and its logins.
The profile in `/workspace/.browser/profile` survives container replacement
and uninstall. Sign out of sites before giving someone else project access.

### Browser troubleshooting

Allow time for the first browser download. If a site asks for a password,
verification code or CAPTCHA, take over in the drawer and complete it
yourself. Tell the agent when it can continue.

## File Manager

Open **Files** in a project chat to browse the workspace. Select a file to
open it with a supported viewer or installed editor. Download a file
directly or choose a folder to build a ZIP. The drawer uses the project's
application backend, which runs file operations inside the container.

### File Manager limits

A folder download can include up to 1 GiB of source files. A project can
build two archives at a time. Each build has five minutes to finish.

### File Manager troubleshooting

If a folder download fails, wait for other builds to finish or select
smaller subfolders. If a file has no editor, check which running apps
[register file openers](../dev/installable-applications/23-application-file-openers.md).

## Terminal

Open **Terminal** in a project chat to start or reattach to that chat's
shell. The host backend relays input and output to a service in the project
container through a bridge and a Unix socket.

### Terminal limits

A shell ends after ten minutes without a viewer. Stopping, restarting or
upgrading Terminal ends all its shells. Save work before updating.

### Terminal troubleshooting

After a dropped connection, reopen Terminal in the same chat. If the
session has expired, a new shell starts. Check its working directory and
environment before resuming.

## Git History

Open **History**, choose a Git repository and select a commit to inspect
its patch. **Switch** checks out the selected commit in detached HEAD.
If there are local changes, review the files before choosing **Save
checkpoint and switch**. The checkpoint includes untracked files that Git
does not ignore. Record its commit ID, especially when already detached.

### Git History limits

The drawer discovers repositories up to six levels under `/workspace`
and skips symlinks. Patches are truncated at 768 KiB. Switching commits
does not move a branch or restore files outside Git. Use **Refresh history**
after another tool changes the working tree.

## Scheduled Tasks

Select the `scheduled-tasks` skill in a project chat. Ask for a reminder
with a time and timezone, for example “Remind me every Monday at 09:00 UTC
to review deployments.” Check the returned task ID and time. Open the clock
in that chat to pause, resume, run or delete a task.

The application stores task definitions per installation. Its scheduler
uses the [application agent runtime](../dev/installable-applications/25-application-agent-runtime.md)
to deliver the stored message in the original chat, even if the browser is
closed. Stopping and updating preserve tasks. Uninstall deletes them.

### Scheduled Tasks limits

An installation supports 100 definitions. Set `maxRuns` to bound recurring
work. A busy chat delays delivery. Multiple missed occurrences result in
one overdue run when the scheduler resumes.

### Scheduled Tasks troubleshooting

Check the timezone, pause state, run count and application status. A paused
task can finish an already started turn. To change the schedule or replace
an exhausted task, delete the definition and create a new one.

## Hello Remote

Use this sample to check an installation. Open its capability explorer from
the sidebar or chat and call the backend. In the Applications panel, refresh
the service and container details and check that the greeting, port and
container match the selected installation. See the
[integration checks](../dev/installable-applications/11-testing.md).
