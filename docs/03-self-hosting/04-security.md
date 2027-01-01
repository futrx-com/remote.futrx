# Security

This page explains what Remote protects, what it doesn't, its main limitations and how to harden your server.

Remote limits the damage an agent can do. It is not a safe place to run hostile code or to host people you don't trust. Read this page before you give Remote valuable code or credentials.

## What Remote protects

- **Projects are kept apart.** Each project runs in its own unprivileged LXC container. Containers can't connect to each other over the network.
- **Everything needs a sign-in.** The app, previews and installed apps check that you are signed in and a member of the project. A preview becomes public only when a project member creates a share link for it.
- **Secrets stay out of the project.** Agents use them through Remote, for one site, and get a placeholder instead of the value. See [Add secrets](../02-user-guide/01-projects.md#add-secrets).
- **Only Caddy faces the internet.** Remote listens on `127.0.0.1`. Caddy serves HTTPS with automatic certificates.
- **SSH takes keys only.** The installer turns off SSH password login.
- **Sign-ins are guarded.** After five failed password attempts, Remote blocks further tries for a while. Remote also supports two-factor authentication.

## What Remote doesn't protect

- **The kernel is shared.** All containers run on the server's Linux kernel. A kernel bug can let code escape its container.
- **Administrators see everything.** An administrator can open every project, chat, file and secret. So can anyone with root on the server.
- **Agents are root in their project.** Agents run as root inside the project container and can reach any site on the internet. Some, such as Claude Code in its default mode, run every command without asking you.
- **Secrets can still be misused.** An agent can do everything the key allows at its site, so give the key as few permissions as possible. A script that an agent leaves in the project can keep using it after the run, until you delete the secret. Agents see the name and site of each secret, so don't put anything private in the site. The agent chooses where in a request the value goes. It can save the value at the site, for example in an issue, where others may read it. Remote removes the value from the site's answers, but a site can repeat it in a form Remote doesn't recognize, such as Base64, and an agent can use that to find it out. An agent can also find out a short value, such as a PIN, by guessing. It can read a session cookie or token that a login returns, which may keep working after you delete the secret. A site that forwards requests to other addresses, such as a scraping service, may send the value along. Sending the value to another site requires entering it again. If you enter a site with `http://`, the value travels unencrypted, and anyone on the way can read it.
- **Variables are open to the project.** Every agent in the project can read its variables, and Remote also writes them to `/workspace/.env`. By default, every project member can read and change them.
- **Agents act with your credentials.** The agent account or API key a chat uses is placed in the project so the agent can use it. The agent can read it, and it can use any token in the project's variables. Hidden instructions in a web page, file or repository (prompt injection) can steer an agent to misuse them.
- **Private apps are unreviewed.** With Developer Mode on, an admin can upload an app that FutrX hasn't reviewed or signed. Its code can reach host data, project data and signed-in sessions. See [Install a private build](../dev/installable-applications/07-publishing.md#install-a-private-build).
- **The Browser app shares your sessions.** If you sign in to a website in a project's Browser app, agents in that project can act on that site as you.
- **Chats outside a project run on the server.** An agent in a loose chat runs directly on the server as root, not in a container. By default, every signed-in user can start one. It can read everything on the server, including secrets and their key.
- **Storage isn't a backup.** Project files survive container replacement and updates, but not a disk failure or a deleted project. See [Back up](03-operations.md#back-up).

## Main limitations

- **One server.** Remote runs on a single machine, with no clustering or failover. If the server is down, everything is down.
- **Shared capacity.** All projects share the server's CPU, memory and disk. By default each container can use up to 4 GiB of memory, 6 CPUs and 2,000 processes.
- **No disk quota for project files.** One project can fill the server's disk. There is also no limit on how many projects users create.
- **No outbound filtering.** Remote doesn't limit where containers connect.
- **Little encryption at rest.** Secrets are encrypted. Variables, saved agent accounts and the key that signs sessions are plain files that only root can read.
- **Unsigned updates.** Updates trust the release tags in the GitHub repository. They don't check signatures.

## Harden your server

1. **Invite only people you trust.** Treat an invitation as broad access to your server.
2. **Keep members off the server itself.** Open **Settings → Permissions** and edit the **member** role. Under `chats`, set the host **create** permission (`chats.host.create`) to **Deny**, so members can't start loose chats. Under `workspace`, deny the `host…` entries too.
3. **Turn on two-factor authentication** in **Settings → Security**. If you use Remote from one device at a time, also turn on **Single active session**.
4. **Keep Developer Mode off** in **Settings → Applications → Installed** unless you review the private apps you upload.
5. **Give projects only the keys they need.** Save them as [secrets](../02-user-guide/01-projects.md#add-secrets), not as variables, where you can. Use tokens with narrow scopes and short lifetimes. If you think a project was compromised, rotate its keys and the agent accounts it used.
6. **Back up encrypted, off the server.** `/opt/remote.futrx/data` and `/root` hold every secret and sign-in. See [Operations](03-operations.md#back-up).
7. **Keep Remote updated.** Security fixes ship in new releases. See [Updates](02-updates.md).
8. **Watch disk space.** Check `df -h` now and then.
9. **Review activity** in **Settings → Audit log**.

## Report a vulnerability

Don't open a public issue. Follow the steps in [SECURITY.md](../../SECURITY.md).
