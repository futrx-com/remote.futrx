# Use a CLI subscription from a backend

## Account sharing and provider terms

> [!WARNING]
> **Do not route multiple people’s requests through one individual account unless the provider explicitly allows it.** This can violate the provider’s terms even if each person signs in to Remote separately. Before enabling a shared app or dev server, ask the provider whether your plan permits multi-user access and automated requests.
>
> [OpenAI’s account sharing policy](https://help.openai.com/en/articles/10471989-openai-account-sharing-policy) limits an individual account to its owner. [Anthropic’s Claude Code rules](https://code.claude.com/docs/en/legal-and-compliance) prohibit routing other users’ requests through personal Claude plans. Confirm which credentials and plan your provider allows for your use case.

## What a request can do

**Only accept trusted prompts.** Each request runs a full agent turn. It can use tools, read project data, change files and consume subscription quota. Remote keeps the prompt and reply in chat history. Switching harnesses can send earlier messages to a different provider. Authenticate callers to your backend, restrict what they can ask for and keep conversations separate when callers should not share history. A public preview that forwards arbitrary prompts can give visitors these same powers.

## Installed Remote applications

Select an existing project chat with a connected account. Its saved harness, model, reasoning effort and account are defaults for subsequent turns.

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

Run these commands **inside the project container** as its usual root user. Remote publishes a private Unix socket at `/workspace/.remote-cli.sock` when the container is ready. The host binds that socket to the project. You can call it directly without an activation step, browser session, project ID or environment key. The main Remote website does not serve these routes.

### Discover available choices

```sh
curl --unix-socket /workspace/.remote-cli.sock http://localhost/api/cli/catalog
```

Here `localhost` supplies the HTTP host header. The connection goes through the socket. The response has a `harnesses` array with the allowed CLIs. Each entry contains `harness`, `label`, `accounts` (ID and label), and `models` (ID, label, `reasoningEfforts` and an optional `defaultReasoningEffort`). Discovery does not consume a chat turn or verify remaining quota.

### Start or continue a conversation

```sh
curl --unix-socket /workspace/.remote-cli.sock http://localhost/api/cli/complete \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"Summarize the test failures."}'
```

Only `prompt` is required. With no `chatId`, Remote creates a project chat and uses the first available harness in the catalog, preferring the configured default. You can specify `harness`, `model`, `reasoningEffort` and `accountId` to set the initial chat defaults. Use IDs returned by the catalog. A successful response contains `chatId`, `turnId` and `output`.

Pass the returned `chatId` to continue the exchange. This example assumes the catalog offers these choices. Replace the sample chat ID with yours.

```sh
curl --unix-socket /workspace/.remote-cli.sock http://localhost/api/cli/complete \
  -H 'Content-Type: application/json' \
  -d '{"chatId":"c0ffee02","prompt":"Which file should I check first?","harness":"codex","model":"gpt-5.4","reasoningEffort":"high","accountId":"default"}'
```

On an existing chat, omitted choices inherit the saved settings. Overrides last for one turn. A different harness starts with its own default account and model. A different model or harness clears inherited effort and service tier. Use `default` for the caller's default account when listed.

A Node backend can make the same calls with the built-in HTTP client.

```js
import http from "node:http"

function cli(route, body, signal) {
  return new Promise((resolve, reject) => {
    const req = http.request({
      socketPath: "/workspace/.remote-cli.sock",
      path: "/api/cli/" + route,
      method: body ? "POST" : "GET",
      headers: { "Content-Type": "application/json" },
      signal,
    }, async res => {
      try {
        res.setEncoding("utf8")
        let data = ""
        for await (const chunk of res) data += chunk
        if (res.statusCode !== 200) throw new Error("CLI request failed (" + res.statusCode + ")")
        resolve(JSON.parse(data))
      } catch (error) {
        reject(error)
      }
    })
    req.on("error", reject)
    req.end(JSON.stringify(body))
  })
}

const { harnesses } = await cli("catalog")
const first = await cli("complete", { prompt: "Summarize the test failures." })
const next = await cli("complete", { chatId: first.chatId, prompt: "Which file should I check first?" })
```

### How Remote limits access

- Remote checks the running project and its membership on each request. The project must have exactly one member and that person must still be registered. A shared container cannot prove which member started a process. For shared projects use the installed app SDK with an authenticated caller.
- **Every process with access to the socket can use that member's permitted project CLI accounts.** Only run trusted code in the workspace. Remote applies the usual account checks and does not issue application tool credentials for socket turns. An account must still be connected and allowed by its provider.
- You can continue an ordinary chat in this project. Host chats, setup repair chats and other projects are excluded, even when the member has access to those projects. Request fields cannot select a user or project.
- Remote closes the listener on container stop or removal and restores it after startup. Reconnect after a restart. No daily renewal is required.

Each request accepts one nonblank prompt up to 32 KiB and waits up to five minutes. Disconnecting requests cancellation. A turn may already have taken actions, so check the chat before retrying. Interactive questions may require an answer in Remote.

| HTTP status | Meaning |
| --- | --- |
| 400 | Invalid input or unsupported selection |
| 403 | Access denied or chat unavailable |
| 409 | Chat or project busy |
| 502 | Turn failed, including provider authorization failures |
| 503 | Remote maintenance or catalog unavailable |
| 504 | Turn timed out |
