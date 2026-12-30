# Use a CLI subscription from a backend

## Account sharing and provider terms

> [!WARNING]
> **Do not route multiple people’s requests through one individual account unless the provider explicitly allows it.** This can violate the provider’s terms even if each person signs in to Remote separately. Before enabling a shared installed app or Futrx app, ask the provider whether your plan permits multi-user access and automated requests.
>
> [OpenAI’s account sharing policy](https://help.openai.com/en/articles/10471989-openai-account-sharing-policy) limits an individual account to its owner. [Anthropic’s Claude Code rules](https://code.claude.com/docs/en/legal-and-compliance) prohibit routing other users’ requests through personal Claude plans. Confirm which credentials and plan your provider allows for your use case.

## What a request can do

**Only accept trusted prompts.** By default each request runs a full agent turn. It can use tools, read project data, change files and consume subscription quota. Remote keeps the prompt and reply in chat history. Switching harnesses can send earlier messages to a different provider. Authenticate callers to your backend, restrict what they can ask for and keep conversations separate when callers should not share history. A public preview that forwards arbitrary prompts can give visitors these same powers.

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

## Stream replies and replace the agent configuration

Read the harness entry from the catalog before showing controls. Both the installed app SDK and the Futrx app socket expose these flags.

| Harness | `stream` | `systemPrompt` | `replaceTools` | `customTools` |
| --- | --- | --- | --- | --- |
| Codex and Codex-based pairings | Yes | Yes | Yes | Yes |
| Claude Code and Claude-based pairings | Yes | Yes | Yes | Yes |
| Pi | Yes | Yes | Yes | No |
| Other harnesses | Yes | No | No | No |

Streaming delivers visible assistant text as the CLI emits it. A delta can contain several tokens or an entire block. The stream excludes reasoning, provider diagnostics and the Remote notification trailer.

**Set the configuration on every request.** Sending either `systemPrompt` or `tools` starts a fresh CLI session for this turn. Remote omits platform and workspace instructions, selected skills and application tool credentials. It supplies earlier user and assistant text from the private chat. A new chat starts without that history. No prior native session or tool output is imported.

- Supply a nonblank `systemPrompt` to replace the configurable prompt. The harness and provider still apply their own mandatory policies and metadata. For example, Claude may include its identity and environment context.
- Set `tools: []` for no tools. Supplying only a system prompt also disables all built-ins. When only tools are supplied, Codex uses an empty base prompt and the other CLIs can supply default instructions.
- Provide an array of functions to expose exactly those functions to the model. The app implements them. Enable streaming so the app can answer calls. Unsupported replacements fail before the CLI starts.
- **Omitting both fields restores regular agent access**, including the harness's normal tools. Do not retry a rejected override by dropping those fields. Choose the policy in your backend, independent of user input.

Keep each system prompt within 32 KiB. Supply up to 32 functions with unique names starting with a letter or underscore, followed by letters, digits, underscores or hyphens, at most 64 characters. Each needs a description and a JSON Schema with `type: "object"`. Descriptions and schemas have a combined 64 KiB limit. Arguments and result text each have a 64 KiB limit per call. Validate the arguments and authorize each operation as the actual app user before accessing data or making changes. Never dispatch arbitrary commands by name.

### Installed app streaming

Use the optional `applications.AgentStreamer` interface with the current SDK. A non-nil `Overrides` replaces the configuration. `Start` can also take an override without functions. The new SDK refuses to run restricted requests on hosts that lack the feature.

```go
streamer, ok := rt.AgentTurns.(applications.AgentStreamer)
if !ok {
    return applications.ErrAgentUnavailable
}
turn, err := streamer.Stream(ctx, applications.AgentTurnRequest{
    RequestID: jobID, OwnerEmail: req.Caller.Email, Prompt: "Where is order 1042?",
    AgentSelection: applications.AgentSelection{Harness: "codex"},
    Overrides: &applications.AgentOverrides{
        SystemPrompt: "Answer order questions using the lookup function.",
        Tools: []applications.AgentTool{{
            Name: "get_order", Description: "Look up a customer's order",
            Parameters: json.RawMessage(`{"type":"object","properties":{"orderId":{"type":"string"}},"required":["orderId"]}`),
        }},
    },
}, func(e applications.AgentStreamEvent) (applications.AgentToolResult, error) {
    switch e.Type {
    case "start":
        saveConversationID(e.ChatID)
    case "delta":
        showText(e.Text)
    case "tool_call":
        return authorizedLookup(req.Caller, e.Name, e.Arguments)
    }
    return applications.AgentToolResult{}, nil
})
```

The example leaves storage, display and lookup to the app. A successful lookup returns `applications.AgentToolResult{Output: text}`. Use `IsError: true` for a recoverable function failure. A handler error or a cancelled context stops the turn. Check the returned error and the final receipt's status. A repeated request ID with identical input returns the existing receipt without replaying live events. Use `Read` for its history. A changed prompt or tool set needs a fresh request ID.

### Futrx app streaming

Send `stream: true` to the same completion endpoint. Omit it for a single JSON response. This example replaces the system prompt and disables all tools.

```sh
curl -N --unix-socket /workspace/.remote-cli.sock http://localhost/api/cli/complete \
  -H 'Content-Type: application/json' \
  -d '{"harness":"codex","prompt":"Describe a sunrise.","systemPrompt":"Answer in haiku.","tools":[],"stream":true}'
```

The response uses server-sent events. Read each `data:` line as JSON. Save `chatId` from `start`, append each `delta.text`, and wait for `done`. An `error` event or a disconnect before `done` means the turn did not complete successfully. Admission errors return a normal HTTP error before streaming begins.

To add a function, send a request like this one.

```json
{
  "harness": "codex",
  "stream": true,
  "systemPrompt": "Answer order questions using the lookup function.",
  "prompt": "Where is order 1042?",
  "tools": [{
    "name": "get_order",
    "description": "Look up a customer's order",
    "parameters": {
      "type": "object",
      "properties": {"orderId": {"type": "string"}},
      "required": ["orderId"]
    }
  }]
}
```

A `tool_call` frame contains `name`, `arguments` and an opaque `callId`. Keep the stream open while your backend processes the call. Return the result on a **second connection** to the same workspace socket. Replace the sample ID with the received value.

```sh
curl --unix-socket /workspace/.remote-cli.sock http://localhost/api/cli/tool-result \
  -H 'Content-Type: application/json' \
  -d '{"callId":"CALL_ID","output":"Order 1042 shipped on Tuesday.","isError":false}'
```

A successful submission returns HTTP 204. A call ID is valid once, while the originating stream is open, for the same project and owner. Keep consuming events because the model can request more functions. The five-minute turn timeout includes function execution.

## Futrx apps

Run these commands **inside the project container** as its usual root user. Remote publishes a private Unix socket at `/workspace/.remote-cli.sock` when the container is ready. The host binds that socket to the project. You can call it directly without an activation step, browser session, project ID or environment key. The main Remote website does not serve these routes.

### Discover available choices

```sh
curl --unix-socket /workspace/.remote-cli.sock http://localhost/api/cli/catalog
```

Here `localhost` supplies the HTTP host header. The connection goes through the socket. The response has a `harnesses` array with the allowed CLIs. Each entry includes the [streaming and configuration flags](#stream-replies-and-replace-the-agent-configuration), `harness`, `label`, `accounts` (ID and label), and `models` (ID, label, `reasoningEfforts` and an optional `defaultReasoningEffort`). Discovery does not consume a chat turn or verify remaining quota.

### Start or continue a conversation

```sh
curl --unix-socket /workspace/.remote-cli.sock http://localhost/api/cli/complete \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"Summarize the test failures."}'
```

Only `prompt` is required. With no `chatId`, Remote creates a private Futrx app conversation in this project and uses the first available harness in the catalog, preferring the configured default. You can specify `harness`, `model`, `reasoningEffort` and `accountId` to set the initial chat defaults. Use IDs returned by the catalog. A successful non-streaming response contains `chatId`, `turnId` and `output`.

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
- **Every process with access to the socket can use that member's permitted project CLI accounts.** Only run trusted code in the workspace. Remote applies the usual account checks and does not issue application tool credentials for socket turns. These turns can use a [protected secret](../../02-user-guide/01-projects.md#use-it-in-setupsh-terminals-and-services) only if **Also let terminals and services use it** is on. An account must still be connected and allowed by its provider.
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
