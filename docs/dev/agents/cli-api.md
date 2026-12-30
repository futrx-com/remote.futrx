# Use a CLI subscription from a backend

## Account sharing and provider terms

> [!WARNING]
> **Do not route multiple people’s requests through one individual account unless the provider explicitly allows it.** This can violate the provider’s terms even if each person signs in to Remote separately. Before enabling a shared installed app or Futrx app, ask the provider whether your plan permits multi-user access and automated requests.
>
> [OpenAI’s account sharing policy](https://help.openai.com/en/articles/10471989-openai-account-sharing-policy) limits an individual account to its owner. [Anthropic’s Claude Code rules](https://code.claude.com/docs/en/legal-and-compliance) prohibit routing other users’ requests through personal Claude plans. Confirm which credentials and plan your provider allows for your use case.

## What a request can do

**Only accept trusted prompts.** Each request runs a full agent turn. It can use tools, read project data, change files and consume subscription quota. Remote keeps the prompt and reply in chat history. Switching harnesses can send earlier messages to a different provider. Authenticate callers to your backend, restrict what they can ask for and keep conversations separate when callers should not share history. A public preview that forwards arbitrary prompts can give visitors these same powers.

## Where conversations live

Remote stores history for each kind of caller in a separate SQLite database under the server data directory.

| Conversation | Database | Who displays it |
| --- | --- | --- |
| Regular Remote chats | `conversations.sqlite` | Remote |
| Installed Remote apps | `app-chats/conversations.sqlite` | The installed app |
| Futrx apps running in project containers | `futrx-app-chats/conversations.sqlite` | The Futrx app |

**Each app owns its UI.** Save the returned chat ID with the app's conversation or customer record. Keep it on your backend and check the end user's access before every request. Remote's chat list, search, direct chat URLs, workspace updates and chat notifications only use the regular database. Usage and audit records retain accounting and attribution without links to private chats.

Project deletion clears its conversations from all three databases. Uninstalling an installed app clears that installation's private chats. An upgrade leaves existing Remote chats in place. Earlier versions did not reliably distinguish automated messages from human conversations.

## Installed Remote apps

Enable `backend.agentTurns` and use [Runtime.AgentTurns](../installable-applications/05-agents-and-events.md#agent-turns). Project installations can pass an empty chat ID to `Catalog` and omit `ChatID` on the first `Start`. Global installations can set `ProjectID` on the first request to choose a project the caller can access. An installed app can also supply an existing authorized Remote chat ID as a settings template. The first call creates a private conversation with those defaults. Repeating the template ID reuses that app installation's private chat for the same owner. No history or native session is copied, and app messages stay out of the template chat.

Use `turn.ChatID` on follow-ups and a fresh `RequestID` for each message. Poll `Read` by request ID for status, output and paginated turn events. `Forget` removes the receipt. The private chat remains available for follow-ups. Remote checks the installation and owner on every access.

Rebuild with the updated SDK to discover choices and send settings. Check the optional catalog interface before using it. Use a new request ID when changing settings.

```go
catalog, ok := rt.AgentTurns.(applications.AgentCatalog)
if !ok {
    return applications.ErrAgentUnavailable
}
choices, err := catalog.Catalog("", req.Caller.Email)
if err != nil {
    return err
}
// Populate the selection from choices after the user picks a model and login.
turn, err := rt.AgentTurns.Start(applications.AgentTurnRequest{
    RequestID: jobID, OwnerEmail: req.Caller.Email, Prompt: prompt,
    AgentSelection: applications.AgentSelection{
        Harness: harness, Model: modelID, ReasoningEffort: effort, AccountID: accountID,
    },
})
```

## Futrx apps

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

Only `prompt` is required. With no `chatId`, Remote creates a private Futrx app conversation in this project and uses the first available harness in the catalog, preferring the configured default. You can specify `harness`, `model`, `reasoningEffort` and `accountId` to set the initial chat defaults. Use IDs returned by the catalog. A successful response contains `chatId`, `turnId` and `output`.

Pass the returned `chatId` to continue the exchange. This example assumes the catalog offers these choices. Replace the sample chat ID with yours.

```sh
curl --unix-socket /workspace/.remote-cli.sock http://localhost/api/cli/complete \
  -H 'Content-Type: application/json' \
  -d '{"chatId":"a1c0ffee02b01234a1c0ffee02b01234","prompt":"Which file should I check first?","harness":"codex","model":"gpt-5.4","reasoningEffort":"high","accountId":"default"}'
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

### Display a conversation in your app

Send `GET /api/cli/chats/{chatId}` over the same socket. It returns a page of `events` in chronological order, with only `user` and `assistant_text` content. Join assistant text chunks by `turnId`. Tool data, credentials and provider diagnostics are excluded. When `hasMore` is true, fetch the previous page with `?beforeSeq=<nextBefore>` and prepend it. A page may contain no visible text if it contains only tool events.

There is no list or search endpoint. Keep a mapping of your app's own threads to their returned IDs. All code with access to the project socket shares one project identity. Separate apps inside a single container are part of the same trust boundary.

### How Remote limits access

- Remote checks the running project and its membership on each request. The project must have exactly one member and that person must still be registered. A shared container cannot prove which member started a process. For shared projects use the installed app SDK with an authenticated caller.
- **Every process with access to the socket can use that member's permitted project CLI accounts.** Only run trusted code in the workspace. Remote applies the usual account checks and does not issue application tool credentials for socket turns. An account must still be connected and allowed by its provider.
- Only a Futrx app conversation from this project and the same registered owner can be continued or read. Ordinary Remote chats, installed app chats and other projects are excluded. Request fields cannot select a user or project.
- Remote closes the listener on container stop or removal and restores it after startup. Reconnect after a restart. No daily renewal is required.

Each request accepts one nonblank prompt up to 32 KiB and waits up to five minutes. Disconnecting requests cancellation. A turn may already have taken actions, so check the conversation in your app before retrying. Use prompts that can complete without interactive approval.

| HTTP status | Meaning |
| --- | --- |
| 400 | Invalid input or unsupported selection |
| 403 | Access denied or chat unavailable |
| 409 | Chat or project busy |
| 502 | Turn failed, including provider authorization failures |
| 503 | Remote maintenance or catalog unavailable |
| 504 | Turn timed out |
