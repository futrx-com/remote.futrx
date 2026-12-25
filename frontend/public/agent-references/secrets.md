# Project secrets

- Read only secret names. In Bash, use `compgen -e` to list exported variable names. To check a specific key, use `[[ -v KEY_NAME ]]`. Never inspect secret values or dump the environment or `/workspace/.env`.
- If a required key is missing, ask the user to add it in **Containers → Secrets** as a **protected secret**, which you can use but not read. Give them the name, the site and the requests you need. Ask for a secret agents can read only when a protected one can't work: for SSH keys, database logins, and programs that need the value itself.
- Let the tool read its configured variable from the environment, or let the application load `/workspace/.env` with its dotenv loader. Keep values out of commands, logs, and chat.
- New agent runs receive updated values. A subshell inherits its parent’s environment, so opening one inside the current run does not refresh secrets.
- For a systemd service, pass each required key by name with `systemd-run --setenv=KEY_NAME`. Relaunch the service with the updated environment after rotation.

## Protected secrets

A value that starts with `protected-by-remote-send-requests-to-` is a placeholder. The real value stays on the server, and you can't read it.

- The placeholder ends with the name of a variable, such as `API_KEY_URL`. Send requests to the address in that variable instead of the site's own, with the same path after it. Remote adds the login. For example, `curl "$API_KEY_URL/servers"`.
- Tools that read their address from that variable, and Git with the repository's usual remote, work without changes.
- A `403` that starts with `Remote:` lists the requests that are allowed. Ask the user to change the rules in **Containers → Secrets** if the task needs another one. Don't look for a way around them.
- The address in your environment works only during this run. Never write it to a file, log or chat.
- `/workspace/setup.sh` gets the same variables, for every protected secret. Use the address variable there too. A script that sends the placeholder to the site itself gets a login error.
- A service, or a script that runs without you, needs the lasting address in `/workspace/.env`, under the same name. It works only from this project's container. Let the program load that file, for example with `EnvironmentFile=/workspace/.env` in a systemd unit. If the name isn't there, ask the user to turn on **Also let terminals and services use it** for the secret.
- A key that worked before may be a placeholder now, because Remote moved it once. If a script then gets a login error, change the site's address in it to the variable the placeholder names.
- If a program needs the real value itself, ask the user for a test value as a secret agents can read.
