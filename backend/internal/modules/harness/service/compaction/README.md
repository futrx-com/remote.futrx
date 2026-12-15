# Handoff scenarios

A handoff moves a chat's history to another agent (harness) or account when
the user switches mid-chat. This page lists what Remote supports and what each
case should do. The full rules are in
[Conversation storage](../../../../../../docs/dev/conversation-storage.md#existing-native-sessions).
This package is the contract each harness takes part through: its rules
(`Rules`, declared in each adapter manifest's `Compaction`), its tokenizer,
and how it recognizes a full context window; the policy itself lives in
`backend/internal/modules/run/service` (`Handoff`).

## When a send hands off

```mermaid
flowchart TD
    S[User sends a message] --> Q{Same agent and account<br/>as the last answer?}
    Q -- yes --> R[Resume its native session<br/>no handoff]
    Q -- no --> G[Giver = agent of the last turn<br/>with assistant or tool output]
    G --> A{Sender may still use<br/>the giver's account?}
    A -- no --> RR[Use Remote's records of the chat;<br/>never export or compact the giver]
    RR --> H
    A -- yes --> H{Receiver has a session<br/>for this chat?}
    H -- no --> F[Fresh receiver:<br/>gets the whole readable history]
    H -- yes --> U[Returning receiver:<br/>gets only what it has not seen]
    F --> FIT[Fit to the receiver's budget]
    U --> FIT
    FIT --> D{Receiver imports<br/>history natively?}
    D -- Codex --> I[Inject into an isolated fork,<br/>then the user's turn]
    D -- others --> P[One handoff_context record<br/>plus the user's request]
```

What is read from the giver:

- A giver that exports its own session (Claude, Codex, Kimi, and Claude Code
  or Codex with another vendor's models) gives its native context, read from
  a fork so the source stays untouched.
- Antigravity, and any history the giver itself only received from a third
  agent (Claude → Antigravity → Kimi → Claude), comes from Remote's own
  retained records of those turns.

## Fitting the history

The budget is a share of the receiver model's context window, counted with the
receiver's official tokenizer, or estimated at 3 bytes per token (4 for Claude
and Antigravity). The user's request is always sent whole.

```mermaid
flowchart LR
    H[History] --> F{Fits?}
    F -- yes --> OK[Deliver]
    F -- no --> CG[compact-giver:<br/>giver compacts a fork]
    CG -- still too big<br/>or unavailable --> CR[compact-receiver:<br/>trial compaction on Codex]
    CR -- still too big<br/>or unavailable --> T[trim: newest whole turns,<br/>tool results dropped,<br/>end of newest message]
    CG -- fits --> OK
    CR -- fits --> OK
    T -- fits --> OK
    T -- nothing fits --> E[Fail: ErrNoHistoryFits]
```

Each step runs only where the agents support it (table below).

## What each agent supports

| | Claude | Codex | withclaude-\* | withcodex-\* | Kimi | Antigravity |
| --- | --- | --- | --- | --- | --- | --- |
| Exports its own session as giver | yes | yes | yes | yes | yes | no, Remote's records |
| Compacts its session as giver | `/compact` on a fork | `thread/compact/start` on a fork | same as Claude | same as Codex | ACP fork + `kimi vis` | no |
| Receives history | in the prompt | imported into a fork | in the prompt | in the prompt | in the prompt (stdin when large) | in the prompt, ≤ 192,000 bytes |
| Trial compaction as receiver | no | yes | no | no | no | no |
| Forks at a checkpoint | yes | yes | yes | yes | no | no |
| Token counting | estimate, published windows | o200k_base | estimate | estimate | Kimi tokenizer | estimate |
| Views handed-over images | Read tool | `view_image` | Read tool | `view_image`, for the vendor's models that take images | ReadMediaFile | file reading |

## Scenarios

| # | Scenario | Expected |
| --- | --- | --- |
| 1 | Keep talking to the same agent and account | Native resume; nothing handed over |
| 2 | Switch to an agent with no session in this chat | Whole readable history, then the request |
| 3 | Switch back to an agent that answered earlier | Only the turns after its bookmark |
| 4 | Chain through three or more agents | Each receiver gets exactly what it missed, no repeats |
| 5 | Switch accounts on the same agent | Handoff like a switch of agent: the material belongs to the giver's account |
| 6 | Giver is Antigravity | Remote's retained records instead of a native export |
| 7 | History does not fit | Fallbacks in order: compact-giver, compact-receiver, trim |
| 8 | Not even the newest turn fits | The end of the newest message is handed over |
| 9 | Request alone does not fit | Refused before anything runs |
| 10 | Receiver rejects the input as too long before working | Retried with less history each time; when nothing smaller is left, `ErrHandoffKeptOverflowing` |
| 11 | Giver out of quota, signed out, or rate-limited | Skips compact-giver, goes to the next fallback |
| 12 | Giver export fails for another reason | Send stops with the giver's error; nothing partial is delivered |
| 13 | Sender cannot use the giver's account (another chat member's, or revoked) | Remote's records of the chat, as for Antigravity; the giver is never exported or compacted. Stops with `ErrGiverAccountUnavailable` only when the receiver needs the giver's account home |
| 14 | Receiver out of quota | Send fails; the retry reuses the cached giver compaction |
| 15 | A run fails or is stopped mid-turn | Next send forks at the last checkpoint and resends what came after |
| 16 | Fork or rewind a chat | Each agent forks its native session at the matching checkpoint, where it can |
| 17 | History holds images | Saved to `/workspace/.uploads/handoff-<hash>.<ext>`; the note names the file |
| 18 | Receiver model cannot view images (such as GLM-5.3 in GLM (Codex)) | A note of what was left out, no file |
| 19 | Kimi's view server dies while exporting | Started once more; if it dies again, the error says why |
| 20 | Receiver session is missing | Retried on a fresh session with the same verified export |

## Tests

- Policy: `backend/internal/modules/run/tests/handoff_*_test.go`
- Per-agent exports and imports: `backend/internal/modules/harness/tests/`
  (`claude_*`, `codex_export_test.go`, `codex_adapter_test.go`, `kimi_acp_test.go`,
  `withclaude_test.go`, `withcodex_test.go`)
