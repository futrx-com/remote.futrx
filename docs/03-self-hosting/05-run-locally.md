# Run Remote locally

You can install Remote on an Ubuntu or Debian machine and open `https://remote.internal` on that same machine. Apps and project previews get their own local HTTPS addresses. You need internet access to install packages and use online agents, but you don't need a domain, public IP address or inbound internet access.

## Before you start

Use a fresh Linux machine or a VM with a desktop you can use directly. If you install inside a VM, open Remote inside that VM. For access from another device, follow [Install](01-install.md) on a separate server.

You need `sudo`, systemd, a working `systemd-resolved` resolver and port 443 available. Check the resolver with `systemctl is-active systemd-resolved`. It should print `active`. The host must use that resolver for DNS.

This is a full system installation. It manages Caddy's configuration, LXD, Node, background services, networking for project containers and potentially swap. It also trusts Caddy's local certificate authority (CA) on your machine. A trusted CA can sign certificates for other sites, too. Protect the machine and never share the CA's private key.

## Install and sign in

1. Run this command from your regular desktop account. Leave out the hostname.

   ```bash
   curl -fsSL https://remote.futrx.com/get | sudo bash -s -- --local
   ```

2. When the installer finishes, print a one-time setup link.

   ```bash
   sudo remote setup-token
   ```

3. Open the link on this machine within 30 minutes. Keep it private. The first person to use it becomes the administrator.
4. Create your administrator account, then [connect an agent and create a project](../01-overview/02-quick-start.md). For later visits, open `https://remote.internal`.

Use **Settings → Updates** for [updates](02-updates.md). Remote keeps the local address and HTTPS settings across updates.

## How local addresses work

The installer routes `remote.internal` and its subdomains to the LXD bridge through `systemd-resolved`. Caddy listens on loopback and the bridge. Project containers can reach those addresses, too. The installer leaves SSH settings alone and applies only the bridge rules in UFW. It does not open ports 80 or 443 to the internet.

| Example address | What it opens |
| --- | --- |
| `https://remote.internal` | Remote |
| `https://notes--demo.remote.internal` | An app named `notes` in the `demo` project |
| `https://demo--5173.dev.remote.internal` | A preview running on port 5173 in `demo` |

These addresses stay local. Sharing a link does not give another device access.

## Troubleshooting

- **Name not found.** Run `getent ahostsv4 remote.internal` and `getent ahostsv4 demo--5173.dev.remote.internal`. Both should show the bridge address from `sudo lxc network get lxdbr0 ipv4.address`. Check that your DNS settings use `systemd-resolved` and that a VPN or proxy is not intercepting these names. If both lookups work but the client cannot find the site, check whether it uses a separate DNS provider and switch it to the system resolver.
- **Certificate warning.** Restart the client and try `curl -I https://remote.internal`. The installer trusts the CA in the system store and, when run with `sudo`, the invoking user's Chromium NSS database. If curl works but a client uses a separate trust store, import only the public certificate from `/var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt` in that client. Keep certificate verification enabled.
- **Connection refused.** Check `systemctl status caddy remote.futrx` and `sudo journalctl -u caddy -n 30`. Confirm port 443 is available on loopback and the LXD bridge.
