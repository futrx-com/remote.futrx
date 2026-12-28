# Project secrets

- Read only secret names. In Bash, use `compgen -e` to list exported variable names. To check a specific key, use `[[ -v KEY_NAME ]]`. Never inspect secret values or dump the environment or `/workspace/.env`.
- If a required key is missing, ask the user for a **protected secret**, which you can use but not read. See [Ask for a key](#ask-for-a-key).
- Let the tool read its configured variable from the environment, or let the application load `/workspace/.env` with its dotenv loader. Keep values out of commands, logs, and chat.
- New agent runs receive updated values. A subshell inherits its parent’s environment, so opening one inside the current run does not refresh secrets.
- For a systemd service, pass each required key by name with `systemd-run --setenv=KEY_NAME`. Relaunch the service with the updated environment after rotation.

## Ask for a key

The user should only have to paste the key. Find out the rest yourself, and tell them exactly what to enter. For example:

> Open the project's settings, select **Secrets**, then **Add protected secret**, and enter:
>
> - **Name:** `HCLOUD_TOKEN`
> - **Value:** a new token from Hetzner Console → Security → API tokens
> - **Site:** `api.hetzner.cloud/v1`

- **Name:** the variable your tool reads the key from.
- **Site:** the base URL of the API, as your tool or its documentation has it, with a fixed part such as `/v1`. It is not the company's website. For Git, it is the host, such as `github.com`. GitHub's API is a different site, `api.github.com`, and needs a secret of its own.
- **Value:** say where to create the key, and which permissions it needs. Never ask for the key in the chat.
- The form has nothing else to fill in. Mention **Advanced** only if you need it: a service or a script that runs without you needs **Also let terminals and services use it**.
- Ask for a secret agents can read only when a protected one can't work: for SSH keys, database logins, and programs that need the value itself.

## Protected secrets

A value that starts with `protected-by-remote-send-requests-to-` is a placeholder. The real value stays on the server, and you can't read it.

- The placeholder ends with the name of a variable, such as `API_KEY_URL`. Send requests to the address in that variable instead of the site's own, with the same path after it.
- Use the placeholder like the real key. Remote replaces it on the way: `curl -H "X-Api-Key: $API_KEY" "$API_KEY_URL/servers"`. That works in login headers and in the username or password of `curl -u`. In URL parameters such as `api_key` it works only for requests that read. A request without a login gets the key as a bearer token.
- Send the placeholder once per request, with no other login beside it. A `400` that starts with `Remote:` means it is somewhere Remote doesn't replace it, such as the path, the query of a `POST` or an unusual header. Use a login header if the site takes one. Otherwise ask the user to choose the place under **Advanced → How the site expects it**. Remote doesn't look into the request's body.
- If a tool reads its address from another variable, set that one for the command: `HCLOUD_ENDPOINT="$HCLOUD_TOKEN_URL" hcloud server list`. Git works with the repository's usual remote.
- A `403` that starts with `Remote:` lists the requests that are allowed. If the task needs another one, ask the user to change **Advanced → Allowed requests**. Don't look for a way around them.
- The address in your environment works only during this run. Never write it to a file, log or chat.
- `/workspace/setup.sh` gets the same variables, for every protected secret. Use the address variable there too. A script that sends the placeholder to the site itself gets a login error.
- A service, or a script that runs without you, needs the lasting address in `/workspace/.env`, under the same name. It works only from this project's container. Let the program load that file, for example with `EnvironmentFile=/workspace/.env` in a systemd unit. If the name isn't there, ask the user to turn on **Advanced → Also let terminals and services use it** for the secret.
- A key that worked before may be a placeholder now, because Remote moved it once. If a script then gets a login error, change the site's address in it to the variable the placeholder names.
- If a program needs the real value itself, ask the user for a test value as a secret agents can read.
