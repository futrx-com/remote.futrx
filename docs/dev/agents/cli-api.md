# Use a CLI subscription from a backend

> [!WARNING]
> **Check your provider’s terms before enabling access.** Using one personal subscription for multiple people can violate the provider’s terms, even through an app. Check with the provider before sharing access or automating requests. A separate Remote login for each person does not give each person a separate provider account.
>
> [OpenAI’s account sharing policy](https://help.openai.com/en/articles/10471989-openai-account-sharing-policy) limits an individual account to its owner. [Anthropic’s Claude Code rules](https://code.claude.com/docs/en/legal-and-compliance) prohibit routing other users’ requests through personal Claude plans. Confirm which credentials and plan your provider allows for your use case.

Create a dedicated project chat in Remote. Select a project-compatible harness, a signed-in subscription account and a model. Those choices are defaults. Each request can override them for one turn. Each call continues the chat, consumes the selected account's quota and saves the prompt and response in its history.

**Only accept trusted prompts.** A turn can use the chat's tools, read project data and change files. Anyone with the project credential can initiate those actions as its owner, discover permitted account labels and choose any harness and account available to that owner in this project. Switching harnesses can send the chat history to a different provider. Keep credentials out of browser bundles, logs and source control. Authenticate callers and restrict what they can ask for, especially on public previews. Use separate chats for users who must not share history.

## Installed Remote applications

Enable `backend.agentTurns` and use [Runtime.AgentTurns](../installable-applications/05-agents-and-events.md#agent-turns) with the selected chat ID and the initiating caller's email. Start the turn in your job, poll its receipt and store `turn.Output`. This path supports idempotent request IDs and needs no additional credential.

Rebuild with the updated SDK to discover choices and send settings. Check the optional catalog interface before using it. Use a new request ID when changing settings.

```go
catalog, ok := rt.AgentTurns.(applications.AgentCatalog)
if !ok {
    return applications.ErrAgentUnavailable
}
choices, err := catalog.Catalog(chatID, req.Caller.Email)
if err != nil {
    return err
}
// Populate the selection from choices after the user picks a model and login.
turn, err := rt.AgentTurns.Start(applications.AgentTurnRequest{
    RequestID: jobID, ChatID: chatID, OwnerEmail: req.Caller.Email, Prompt: prompt,
    AgentSelection: applications.AgentSelection{
        Harness: harness, Model: modelID, ReasoningEffort: effort, AccountID: accountID,
    },
})
```

## Project dev servers

Enable access once per dedicated project chat. Use the main Remote installation URL over HTTPS with your signed-in browser session. You need project access and permission to manage project secrets.

```http
POST /api/cli/access
Content-Type: application/json

{"chatId":"c0ffee02"}
```

Remote generates the credential, stores it in the project's managed secrets and supplies it to the container. The 201 response includes a `providerNotice` and the environment variable name in `environmentKey`, for example `REMOTE_CLI_TOKEN_c0ffee02`. Display the notice when configuring access. Read that variable from the server environment or use your project's dotenv loader. Pass it by name to a systemd service. Restart an existing service to pick up a new value.

**This grant is shared across the project.** Processes and people who can read project secrets or the workspace `.env` can act as the granting user for that chat. Enable it only in a trusted project. Never forward a browser session to the server.

There is no scheduled expiry. The grant survives sign-out, backend restarts and container replacement. Repeating the POST rotates the credential and binds it to the new caller. To revoke future calls, send `DELETE /api/cli/access` with the same JSON and browser session (204), or remove the managed secret. Editing its value also invalidates the grant. Stop any active turn separately in Remote.

Send `GET /api/cli/catalog` with the managed credential in the Authorization header using the Bearer scheme. The response contains a `harnesses` array and a `providerNotice` to display beside the account selector. Each entry contains `harness`, `label`, `accounts` (ID and label), and `models` (ID, label, `reasoningEfforts` and an optional `defaultReasoningEffort`). Model availability depends on the CLI catalog and the selected subscription. The catalog does not verify quota.

Send IDs from that response to `POST /api/cli/complete`. For example, if the catalog offers these values, use this JSON body.

```json
{
  "harness": "codex",
  "model": "gpt-5.4",
  "reasoningEffort": "high",
  "accountId": "default",
  "prompt": "Summarize the test failures."
}
```

Only `prompt` is required. Omitted or empty choices inherit chat settings. A different harness starts with its own default account and model. A different model or harness clears inherited effort and service tier. Use `default` for the caller's default account when listed. Unsupported combinations return 400. Overrides leave the saved settings and token intact.

For example, set `REMOTE_ORIGIN` to your installation's origin and use the returned environment key in your Node server. Call this function inside the job that needs the result.

```js
async function askCLI(prompt, { harness, model, reasoningEffort, accountId } = {}, signal) {
  const response = await fetch(new URL("/api/cli/complete", process.env.REMOTE_ORIGIN), {
    method: "POST",
    headers: {
      Authorization: `Bearer ${process.env.REMOTE_CLI_TOKEN_c0ffee02}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ prompt, harness, model, reasoningEffort, accountId }),
    signal,
  })
  if (!response.ok) throw new Error(`CLI request failed (${response.status})`)
  const { turnId, output } = await response.json()
  return { turnId, output }
}
```

Each request accepts one nonblank prompt up to 32 KiB. Remote rechecks the owner's registration, project access and account permissions. Calls follow the chat's current settings without reauthorization. Host and setup repair chats are excluded.

The request waits up to five minutes. Disconnecting requests cancellation. A turn may already have taken actions, so check the chat before retrying. Interactive questions may require an answer in Remote.

| HTTP status | Meaning |
| --- | --- |
| 400 | Invalid input |
| 401 | Missing or invalid credentials |
| 403 | Access denied or chat unavailable |
| 409 | Chat or project busy |
| 502 | Turn failed, including provider authorization failures |
| 503 | Remote maintenance |
| 504 | Turn timed out |
