<!--
Branch from qa and target qa. Keep the change focused on one issue.
Sign off your commits with git commit -s. Run the relevant checks locally.
See CONTRIBUTING.md and https://github.com/futrx-com/remote.futrx/pull/430.
Replace the prompts and remove sections that do not apply.
-->

## What

<!-- One item per issue or outcome. Keep each example in its own Why line. -->

1. **Describe the first observable change.**\
   **Why:** Give a concrete example of the problem this fixes.
2. **Describe the next observable change.**\
   **Why:** Show what went wrong in that case and who it affected.

<!-- Complete the issue reference with the real number. -->
Closes #

## How

1. Explain the implementation decision behind the change.
2. Describe any constraints or trade-offs reviewers should know about.

## Layers touched

<!-- Group by responsibility. Use the complete repository-relative path for
each file. After opening the PR, copy the file links from its Files changed
tab. Replace PR_NUMBER and each hash below, including in the diagram.
Use Added, Modified, Removed or Renamed. Include relevant tests and docs. -->

| Layer | Location | Change | What changed | Why |
| --- | --- | --- | --- | --- |
| First component | [`path/to/first.ext`](https://github.com/futrx-com/remote.futrx/pull/PR_NUMBER/files#diff-FIRST_HASH) | Modified | Describe the behavior. | Explain why this layer changed. |
| Second component | [`path/to/second.ext`](https://github.com/futrx-com/remote.futrx/pull/PR_NUMBER/files#diff-SECOND_HASH) | Added | Describe its responsibility. | Explain why it is needed. |

<!-- Name the flow after the behavior. Use the same PR diff URLs as the
table. Repeat for another flow if useful. Omit for a single-file change. -->

## How the components interact

Select a component to open its change in this PR.

```mermaid
flowchart LR
    First["First component"] -->|passes data to| Second["Second component"]
    click First href "https://github.com/futrx-com/remote.futrx/pull/PR_NUMBER/files#diff-FIRST_HASH"
    click Second href "https://github.com/futrx-com/remote.futrx/pull/PR_NUMBER/files#diff-SECOND_HASH"
```

## Testing

<!-- What did you run? Paste commands or short logs. -->

- [ ] `go test ./...` passes (backend and catalog)
- [ ] `npm test` passes (frontend)
- [ ] `gofmt` / `go vet ./...` clean
- [ ] `npm run build` succeeds
- [ ] Infra tests (if `infra/` changed):
  - [ ] `bash infra/tests/health-check-test.sh`
  - [ ] `bash .github/scripts/classify-release-test.sh`

## UI changes

<!-- Skip if N/A. -->

- [ ] Screenshots or screen recording attached
- [ ] Slot contract still valid (no new modal/menu without a slot)
- [ ] Tested in a real project workspace (not just `npm run dev`)

## Docs

<!-- Skip if N/A. -->

- [ ] `README.md` updated for user-facing behavior
- [ ] `docs/` updated for architecture / agent / app changes
- [ ] `CONTRIBUTING.md` updated if workflow changed
