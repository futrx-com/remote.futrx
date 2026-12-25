# Operations

This page lists Remote's services and files, the commands you use day to day, and how to back up and recover your server.

## Services

| Service | What it does |
| --- | --- |
| `remote.futrx` | The Remote app. It listens only on `127.0.0.1:7682`. |
| `caddy` | Serves HTTPS on ports 80 and 443 and renews certificates. |
| LXD | Runs one container per project, named after the project. |
| `lxc-ipv4-heal.timer` | Every minute, repairs project containers that lost their network address. |
| `futrx-lxd-forward` | At boot, lets container traffic through the firewall. |

## Where things live

| Path | What's there |
| --- | --- |
| `/opt/remote.futrx` | The installed release. Updates overwrite it. |
| `/opt/remote.futrx/data` | Remote's data: users, sign-in keys, settings, chats, project secrets, saved agent accounts and API keys, app packages and app data. |
| `/etc/remote.futrx/vault.key` | The key that protected secrets are encrypted with. It exists once you add one. |
| `/var/lib/remote/projects/<project>/workspace` | A project's files. Its container sees them as `/workspace`. |
| `/var/lib/remote/projects/<project>/agent-home` | A project's agent sign-ins, sessions and settings. |
| `/root` | The agent CLIs' own sign-ins and settings on the server. |
| `/opt/remote.futrx/data/self-update/run.log` | The log of the latest update. |

`<project>` is the project's short name, as shown in its preview addresses.

The files in `/opt/remote.futrx/data` and `/root` hold secrets. Only root can read them. Only protected secrets are encrypted. To keep their key somewhere else, set `VAULT_KEY_FILE` for the `remote.futrx` service.

## Everyday commands

Check that Remote and Caddy are running:

```bash
systemctl status remote.futrx caddy
```

Follow the logs:

```bash
sudo journalctl -u remote.futrx -f
sudo journalctl -u caddy -f
```

Restart Remote. A restart cuts off chats that are running, so do it when no agent is working.

```bash
sudo systemctl restart remote.futrx
```

List the project containers:

```bash
sudo lxc list
```

Check free disk space. Project files have no disk quota, so one project can fill the disk.

```bash
df -h / /var/lib/remote
```

In the app, **Settings → Info** shows the version and the server's CPU, memory, storage and network use. Each project's settings show the same for its container.

## Back up

Remote doesn't make backups. Project files survive updates and container replacement, but they sit on the same disk as everything else. A disk failure or a deleted project loses them.

Back up these paths:

- `/opt/remote.futrx/data`
- `/var/lib/remote/projects`
- `/root`

1. Stop Remote, so the chat database is in a consistent state:

   ```bash
   sudo systemctl stop remote.futrx
   ```

2. Create the archive:

   ```bash
   sudo tar -czpf /var/backups/remote-$(date +%F).tar.gz \
     --exclude=/root/.cache --exclude=/root/.npm --exclude=/root/go \
     /opt/remote.futrx/data /var/lib/remote/projects /root
   ```

3. Start Remote again:

   ```bash
   sudo systemctl start remote.futrx
   ```

4. Encrypt the archive and copy it off the server. It contains every secret and sign-in.

If you use protected secrets, also copy `/etc/remote.futrx/vault.key`, and store it apart from the archive. Whoever has both can read them. Without the key you have to enter their values again.

To restore on the same server, stop Remote, run `sudo tar -xzpf /var/backups/remote-<date>.tar.gz -C /`, then start Remote.

Tools installed in a container outside `/workspace` are not in the backup. Put their install commands in `/workspace/setup.sh` instead. See [Updates](02-updates.md#what-an-update-keeps).

## Recover

### A project doesn't work

Open the project's settings:

- **Start project** or **Stop project** starts or stops its container.
- **Force restart** kills the container and boots it fresh. Use it when the project doesn't respond. Anything not saved to disk inside the container is lost.
- **Repair network** fixes a container that runs but can't reach the internet.

The project's files and agent sign-ins live outside the container, so these actions keep them.

### An update failed

1. Open **Settings → Updates** and read the **Installer log**. The same log is in `/opt/remote.futrx/data/self-update/run.log`.
2. Fix the cause, for example free up disk space.
3. Select **Retry update to …** or **Retry deploy of …**.

If the app doesn't open at all, run the updater on the server instead. It is safe to run again.

```bash
sudo bash /opt/remote.futrx/infra/update.sh
```

A failed patch update puts the previous version back when it safely can. A failed minor or major update doesn't roll back. Running the updater again finishes the job.

### Remote doesn't start

1. Look at the status and the last log lines:

   ```bash
   systemctl status remote.futrx
   sudo journalctl -u remote.futrx -n 100 --no-pager
   ```

2. If the server setup itself is broken, run the installer again with the same hostname. This repairs the whole setup and restarts Remote. Your data stays.

   ```bash
   sudo bash /opt/remote.futrx/infra/install.sh remote.example.com
   ```
