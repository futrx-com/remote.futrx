# Install

To use Remote on the same machine without a public IP address or domain, see [Run Remote locally](05-run-locally.md). This page covers installation on a public server.

## What you need

- A server running Ubuntu or Debian, with a public IPv4 address. Every project runs on this one machine, so size it for the work you plan.
- Root or `sudo` access.
- A hostname for Remote, such as `remote.example.com`. It must be a DNS name, not an IP address.
- SSH login with a key. The installer turns off SSH password login. Before you start, check in a second terminal that your key works.
- Ports 80 and 443 open to the internet, including in your cloud provider's firewall. No other program, such as nginx or Apache, may use them.

Use a fresh server if you can. The installer changes system settings such as SSH, firewall rules and swap.

## Set up DNS

Remote needs the hostname plus two wildcard names. Each project preview and each installed app gets its own HTTPS address under them. Caddy gets the certificates from Let's Encrypt for you.

### If you own a domain

Create these records. Point each one at your server's public IPv4 address.

| Name | Type | Used for |
| --- | --- | --- |
| `remote.example.com` | A | Remote itself |
| `*.remote.example.com` | A | Installed apps, at `<app>--<project>.remote.example.com` |
| `*.dev.remote.example.com` | A | Project previews, at `<project>--<port>.dev.remote.example.com` |

### If you want a free hostname

- [DuckDNS](https://www.duckdns.org): sign in, add a name such as `yourname`, and set its IP to your **server's** address. The page fills in the address of the computer you are browsing from, which is usually wrong. DuckDNS answers for every subdomain, so you need no other records. Install with `yourname.duckdns.org`.
- [deSEC](https://desec.io): a non-profit DNS host. Register a `yourname.dedyn.io` name and create the three records from the table under it.

Some company networks block all of `*.duckdns.org`. If previews don't open at work, a domain you own avoids this.

## Run the installer

1. Connect to the server over SSH.
2. Run this command. Replace `remote.example.com` with your hostname, without `https://`.

   ```bash
   curl -fsSL https://remote.futrx.com/get | sudo bash -s -- remote.example.com
   ```

3. Wait until it prints a summary that starts with **Installed at**. Building the project base image alone can take up to 10 minutes.

The installer:

- checks that the hostname points at this server, and stops if it doesn't;
- installs what Remote needs: Caddy for HTTPS, LXD for project containers, Node, and pinned versions of the agent CLIs;
- downloads the latest Remote release to `/opt/remote.futrx`, builds it and starts the `remote.futrx` service;
- builds the base image that every project container starts from;
- turns off SSH password login;
- opens ports 80 and 443 if the UFW firewall is active.

If the DNS check fails because your records go through a proxy or haven't spread yet, add `--skip-dns-check` to the end of the command. Caddy still needs the names to reach this server before it can get certificates.

## Get the setup link

When Remote starts for the first time, it writes a one-time setup link to the server log. The link works once, for 30 minutes.

1. Show the link:

   ```bash
   sudo journalctl -u remote.futrx | grep -A2 "first-time setup" | tail -n 3
   ```

   It looks like `https://remote.example.com/?token=...`.

2. If the link has expired or you can't find it, print a new one. The old link stops working.

   ```bash
   sudo remote setup-token
   ```

3. Open the link on your device and create the administrator account.

Keep the link private. Whoever uses it first becomes the administrator.

## Next steps

- Connect an agent and create your first project: [Quick start](../01-overview/02-quick-start.md).
- Learn the app: [User guide](../02-user-guide/README.md).
- Keep Remote current: [Updates](02-updates.md).
