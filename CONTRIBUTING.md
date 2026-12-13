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

Start with the [PR template](.github/PULL_REQUEST_TEMPLATE.md). Use the
five-column review table from [PR #430](https://github.com/futrx-com/remote.futrx/pull/430)
and the clickable diagrams from [PR #523](https://github.com/futrx-com/remote.futrx/pull/523).

### What

Give each issue or outcome its own numbered item. Put a concrete example
on the **Why** line directly under the change it explains. Keep the closing
issue reference on its own line after the list.

```markdown
1. **Keep background commands running after the reply.**\
   **Why:** A 40-second check could be cut off when the session closed after 30 seconds.
2. **Show the command each subagent ran.**\
   **Why:** Two entries labeled “Bash · completed” left reviewers guessing which agent ran the tests.

Closes #526
```

### How

Summarize the implementation decisions in a short numbered list. Explain
constraints or trade-offs that affect the outcome. For example, a launch
receipt confirms that a job started. The UI needs a separate completion
event before it can show success.

### Layers touched

Group rows by responsibility. Under **Location**, use the full path from
the repository root as the link text. Give each file its own link, even
when several files share a directory. Include tests and docs. Under
**Change**, use Added, Modified, Removed or Renamed. Explain the behavior
and the reason for changing that layer separately.

These two rows link to the changes in PR #523.

| Layer | Location | Change | What changed | Why |
| --- | --- | --- | --- | --- |
| Saved login | [`backend/internal/features/harness/integration/runner/logins.go`](https://github.com/futrx-com/remote.futrx/pull/523/files#diff-d0657a5248e348ddaf50845ae80abefbd16cbac57a89bf6a49c7262350d1461f) | Modified | Saves and restores a directory of login files. | Kimi stores credentials across several files. |
| Account home | [`backend/internal/features/harness/integration/runner/accounts.go`](https://github.com/futrx-com/remote.futrx/pull/523/files#diff-02e25ce1b412704c797932f05fab0a6dedb2e2a100d141491704989731a48ec0) | Modified | Gives each account its own home directory. | Antigravity reads the login from HOME. |

### Link files and diagram components to the PR

1. Once the PR has a number, open **Files changed**. Select each file in
   the file tree and copy its full URL, including `/pull/<number>/files#diff-<hash>`.
   A link to a specific changed line can also include a line suffix.
2. Use that URL in the table. Check that it opens the right file inside this
   PR. A commit, branch or source-file URL loses the PR review context.
3. For a change spanning components, name the diagram after the behavior.
   Give each node an ID and a short label. Add a `click` line for each ID
   using the same URL as its table entry. If a component spans files, link
   the node to its main change and keep the other links in the table.
4. Preview the description. Click each component and check its destination.
   Replace all example numbers, paths and hashes before requesting review.

For example, both components below open their changes in PR #523.

```mermaid
flowchart LR
    Login["Saved login"] -->|restored into| Home["Account home"]
    click Login href "https://github.com/futrx-com/remote.futrx/pull/523/files#diff-d0657a5248e348ddaf50845ae80abefbd16cbac57a89bf6a49c7262350d1461f"
    click Home href "https://github.com/futrx-com/remote.futrx/pull/523/files#diff-02e25ce1b412704c797932f05fab0a6dedb2e2a100d141491704989731a48ec0"
```

### Testing and documentation

List the checks you ran, their results and any untested behavior. For UI
changes, include a screenshot or recording with sensitive information
removed. Identify any guides that changed with the behavior.

## Development

Setting up and running the project, the architecture rules and checks for
each part of the code, and testing a change on a QA server are all in
[`.development/`](.development/README.md).
