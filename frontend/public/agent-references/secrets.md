# Project secrets

Check names only with `[[ -v API_KEY ]]` or list them with `compgen -e`. Never inspect values, dump the environment or print `/workspace/.env`. Keep keys and gateway URLs out of logs and chat.

- **Missing key** — [ask the user to add it](#ask-for-a-key).
- **Variable** — let the tool read it from the environment.
- **Secret** — you can use it but not read it. Go through Remote's gateway as shown below.

## Use a secret

A secret named `API_KEY` gives you two environment variables. Use both.

- `$API_KEY_URL` is the gateway address. Append the endpoint path.
- `$API_KEY` is a placeholder. Put it where the API expects the key.

```bash
curl -H "X-Api-Key: $API_KEY" "$API_KEY_URL/servers"
```

Remote replaces the placeholder in headers, paths, queries and bodies. **Use it only for authentication.** A message, issue or file containing it could publish the real key. Redaction only covers the reply.

Git, `hcloud` and `wrangler` usually work unchanged. If login fails, check the base URL. Direct calls bypass Remote. The placeholder `protected-by-remote-send-requests-to-API_KEY_URL` means use `$API_KEY_URL`.

## Ask for a key

Direct the user to **Project settings → Secrets → Add secret**. Never ask for the key in chat.

- **Name** — give the exact variable, e.g. `HCLOUD_TOKEN`.
- **Value** — link to key creation and specify the minimum permissions.
- **Site** — give the API base URL including any fixed path, e.g. `api.hetzner.cloud/v1`. For GitHub, use `github.com` for Git and `api.github.com` for API calls.

For SSH, database logins or local signing, request a test credential as a variable.

## Setup and services

Key changes take effect on the next agent run. A subshell won't refresh them.

`setup.sh`, terminals and services can use every secret with the same two environment variables. The gateway URL works only inside this project's container.

In a service, load `/workspace/.env` (`EnvironmentFile=/workspace/.env` for systemd). Restart it after key changes.
