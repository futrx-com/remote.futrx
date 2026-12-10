# Git history and restore

Git History is an optional application. It lists the Git repositories in a
project workspace, shows each commit's patch, and switches a repository to an
earlier commit in detached HEAD. When the working tree has uncommitted changes,
it saves them in a checkpoint commit before switching.

Install **Git History** from the project's Applications page, or globally from
**Settings → Applications** to add it to every existing project. If it is not
listed, an administrator first adds it to the server from **Settings →
Applications → Marketplace**. The **History** button then appears in project
chats once the workspace holds a repository; Remote checks again after each
agent run. Git runs only inside the project's container, never on the Remote
server, so chats outside a project have no History drawer.

See the [Git History usage](https://github.com/futrx-com/remote-applications/blob/main/applications/g/git-history/README.md#use),
its [limits](https://github.com/futrx-com/remote-applications/blob/main/applications/g/git-history/README.md#limits),
and [what it does not do](https://github.com/futrx-com/remote-applications/blob/main/applications/g/git-history/README.md#what-git-history-does-not-do).

## Related documentation

- [Files, Terminal, and application editors](05-files-terminal-and-application-editors.md)
- [Everyday workflows](11-everyday-workflows.md#make-a-risky-change-with-a-recovery-point)
- [Troubleshooting](12-troubleshooting.md#git-history)
- [Known limitations](../known-limitations.md)
