# Project secrets

Check names only with `[[ -v API_KEY ]]` or list them with `compgen -e`. Never inspect values, dump the environment or print `/workspace/.env`. Keep keys and gateway URLs out of logs and chat.

- **Missing key** — [ask the user to add it](#ask-for-a-key).
- **Variable** — let the tool read it from the environment.
- **Secret** — you can use it but not read it. Go through Remote's gateway as shown below.

## Use a web secret

Your instructions end with a list of the project's secrets. Each line has the site the user saved the secret for and the variable with its gateway address:

- `$SHOP_EMAIL`, `$SHOP_PASSWORD` for `https://shop.example.com`: send requests to `$SHOP_EMAIL_URL`

To call `https://shop.example.com/api/login`, replace the site with the gateway address and keep the path. Put each placeholder where the API expects the value.

```bash
curl "$SHOP_EMAIL_URL/api/login" --json "{\"email\":\"$SHOP_EMAIL\",\"password\":\"$SHOP_PASSWORD\"}"
```

- **Don't ask for the URL**, or whether the secret may be sent there. The user chose the site when saving the secret. Ask only for a path or field you can't find out.
- **Any place works.** Remote replaces placeholders in headers, paths, queries and bodies. Use the field the user or the API names.
- **Session cookies** work. Keep them in a cookie jar, such as `curl -b jar -c jar`, and use the same gateway address for the whole session. Each cookie belongs to one address.
- **Several secrets** of the same site work in one request, through any of their gateway addresses. For a secret of another site, Remote refuses the request and names the right address.
- **A listed secret isn't set?** It has the name of a login your own CLI uses, such as `ANTHROPIC_API_KEY`, so Remote keeps it from you. Don't ask for it again. Load it only for the command that needs it: `(set -a; . /workspace/.env; set +a; npm test)`.
- **Don't publish a secret.** Unless the user asks, never put one in a message, issue or file that others can read. They would see the real value. Redaction only covers the reply.

No list, as in a script? The gateway address of `API_KEY` is usually in `$API_KEY_URL`.

`hcloud` and `wrangler` usually work unchanged. If login fails, check the base URL. Direct calls bypass Remote. The placeholder `protected-by-remote-send-requests-to-API_KEY_URL` means use `$API_KEY_URL`.

## Ask for a key

Don't only say that a key is missing. Tell the user exactly what to enter in **Project settings → Secrets → Add secret**, so they only have to paste the key. Never ask for the key in chat.

- **Name** — give the exact variable, e.g. `HCLOUD_TOKEN`.
- **Value** — link to key creation and specify the minimum permissions.
- **Site** — give the API base URL including any fixed path, e.g. `api.hetzner.cloud/v1`.

## SSH and databases

Choose SSH / SFTP, PostgreSQL or MySQL in Add secret. Ask for the host, user,
port and database name if needed. The user enters the password or private
key and verified OpenSSH host public key directly in Secrets. Use a limited
account. Anyone in this container can use its full permissions.

The login has only a URL variable. Run the bridge in this container using
the variable name, without a dollar sign. Download it from the Remote host
that serves this guide. Keep the bridge running while using the client.

```sh
curl -fsS "https://$host/agent-references/vault-bridge.cjs" -o vault-bridge.cjs
node vault-bridge.cjs DEPLOY_URL 10022
```

From another terminal, use `ssh -p 10022 deploy@127.0.0.1` or
`scp -P 10022 file deploy@127.0.0.1:dir/`. The bridge presents its own
SSH host identity. Remote checks the upstream host key before login.

For PostgreSQL start a bridge with `node vault-bridge.cjs REPORTS_URL 15432`
and use `psql -h 127.0.0.1 -p 15432 -U reader reports`.
For MySQL use `node vault-bridge.cjs ORDERS_URL 13306` and
`mysql -h 127.0.0.1 -P 13306 -u reader orders`. Substitute the saved user
and database. No client password is needed. The local port speaks the
native protocol on loopback. The bridge connects over HTTPS and Remote
verifies the database server over TLS.

Project apps with mail access can use the project’s shared mailboxes.
Mail secrets have no environment variables. Remote keeps the password.

## Setup and services

Key changes take effect on the next agent run. A subshell won't refresh them.

`setup.sh`, terminals and services can use web secrets with the same two environment variables. The gateway URL works only inside this project's container.

In a service, load `/workspace/.env` (`EnvironmentFile=/workspace/.env` for systemd). Restart it after key changes.
