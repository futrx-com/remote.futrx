# Project secrets

- Read only secret names. In Bash, use `compgen -e` to list exported variable names. To check a specific key, use `[[ -v KEY_NAME ]]`. Never inspect secret values or dump the environment or `/workspace/.env`.
- If a required key is missing, ask the user to add it in **Containers → Secrets**. Give the user the key name. They enter the value there, including any line breaks.
- Let the tool read its configured variable from the environment, or let the application load `/workspace/.env` with its dotenv loader. Keep values out of commands, logs, and chat.
- New agent runs receive updated values. A subshell inherits its parent’s environment, so opening one inside the current run does not refresh secrets.
- For a systemd service, pass each required key by name with `systemd-run --setenv=KEY_NAME`. Relaunch the service with the updated environment after rotation.
