# Contributing to remote.futrx

Everyone is welcome to contribute. The most important rule is simple:

> **Everything starts with an issue. No issue, no pull request.**

Every bug fix, feature, refactor, documentation change, and other improvement
must be connected to an open issue before work begins. The issue is where we
agree on the problem, keep decisions visible, and prevent duplicated work.

## How to open a new problem

First, [search the open issues](https://github.com/futrx-com/remote.futrx/issues)
to see whether the problem has already been reported.

- If an issue already exists, add any useful context there instead of opening
  a duplicate.
- If no issue exists, [open a new issue](https://github.com/futrx-com/remote.futrx/issues/new/choose)
  and choose the template that best matches the problem.
- Do not publish security vulnerabilities in a public issue. Follow the
  private reporting instructions in [SECURITY.md](SECURITY.md).

This rule also applies to every new feature and feature request. Before
starting a new feature, open a **Feature request** issue—even when the change
seems small. Explain the user problem, the result you want, and how you will
know the feature is complete. A pull request must not be the first place a new
feature is proposed.

Write the issue so that someone unfamiliar with the problem can understand it.
Include:

1. A clear title describing one problem.
2. What you were trying to do and why it matters.
3. What happened and what you expected instead.
4. Steps to reproduce the problem, if it is a bug.
5. What a successful result should look like.
6. Relevant screenshots, logs, versions, or links. Remove secrets and personal
   information first.

Keep one issue focused on one problem. If the work contains separate problems,
open separate issues so each can be discussed, assigned, and completed on its
own.

## Assign an issue to yourself

Anybody can claim an open issue, including first-time contributors. You do not
need repository access and you do not need to wait for a maintainer.

1. Open the issue you want to work on and check its current assignees.
2. Add a new comment containing exactly:

   ```text
   /assign
   ```

3. The bot will add you as an assignee and react to your comment with a
   thumbs-up.

You may self-assign any open issue. If somebody is already working on it,
coordinate with them in the issue before starting so effort is not duplicated.

## Connect every pull request to an issue

A pull request is the implementation of an issue, not the beginning of a new
discussion. Open and assign the issue first, then create your branch from
`qa` and make the change.

Every pull request must:

- target the `qa` branch;
- stay within the scope agreed in its issue; and
- include `Fixes #123` or `Closes #123` in the pull request description,
  replacing `123` with the real issue number.

This link is mandatory, including for small changes and draft pull requests.
**A pull request that is not connected to an issue will be rejected and closed
without review.**

## Write the pull request description

Follow [PR #523](https://github.com/futrx-com/remote.futrx/pull/523) and the
[pull request template](.github/PULL_REQUEST_TEMPLATE.md). Name the area and
the outcome in the title, for example **Chat: Show background tasks and
subagent commands**.

### What

Number the changes a reviewer can observe. Start each item with the outcome
in bold. On the next line, explain the problem it solves. Put the closing
issue reference on its own line after the list.

```markdown
1. **Each subagent shows the commands it ran.**\
   **Why:** A list of completed Bash calls gave no clue which checks ran.

Closes #526
```

### How

Use a short numbered list for the decisions a reviewer needs to understand.
Explain constraints, trade-offs and limits. For example, a harness can
acknowledge a launch before the job finishes, so the UI waits for a separate
completion event before showing success.

### Layers touched

Group files by directory or responsibility. Give the common path above the
table if you shorten directory names. Link each filename to its change in
the PR. Include tests and documentation alongside the implementation.

| Path | Files | What changed |
| --- | --- | --- |
| `backend/internal/features/harness/service/adapter/` | [`manifest.go`](https://github.com/futrx-com/remote.futrx/pull/523/files#diff-1186c32c141d7d31edbe202c1848aac9594732d56e892e941b75bdf12bae7404) | Describes how a harness selects an account home |

### Show the flow

For changes that span components, add a Mermaid flowchart under a heading
that names the behavior. PR #523 shows the runtime path and the settings
page separately. Use short labels and link each relevant box to the same
diff as its file in the table. Skip diagrams that add no information.

Once the PR has a number, open **Files changed**, copy the link to each
file's diff and edit the description. Use the full URL in both the table and
the Mermaid `click` line. For example, this box opens the runner change in
PR #523.

````markdown
## How a chat runs on a saved account

```mermaid
flowchart LR
    Chat["Chat"] -->|pinned account| Runner["Runner"]
    click Runner href "https://github.com/futrx-com/remote.futrx/pull/523/files#diff-d0657a5248e348ddaf50845ae80abefbd16cbac57a89bf6a49c7262350d1461f"
```
````

Preview the description, check the links and replace all example issue
numbers and URLs. Include the checks you ran, their results and any
untested behavior. For UI changes, show the result in a screenshot or
recording with sensitive information removed.

## Development

Setting up and running the project, the architecture rules and checks for
each part of the code, and testing a change on a QA server are all in
[`.development/`](.development/README.md).
