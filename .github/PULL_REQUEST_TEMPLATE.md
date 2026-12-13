<!--
Branch from qa and target qa. Keep the change focused on one issue.
Sign off your commits with git commit -s. Run the relevant checks locally.
Follow CONTRIBUTING.md and https://github.com/futrx-com/remote.futrx/pull/523.
Replace the prompts and remove sections that do not apply.
-->

## What

<!-- Repeat the numbered item for each distinct outcome. -->

1. **What changes for users or maintainers?**\
   **Why:** What problem did they face before?

<!-- Complete the issue reference with the real number. -->
Closes #

## How

1. Explain the main implementation decision and why it fits the problem.
2. Describe any constraints, trade-offs or limits reviewers should know about.

## Layers touched

<!-- Group by directory. State any shared path prefix here. Once the PR is
open, link each filename to its diff in Files changed. Include tests and docs. -->

| Path | Files | What changed |
| --- | --- | --- |
| `directory/` | `filename` | Describe the change in this layer. |

<!-- For changes spanning components, add a section per useful flow here.
Name each section after the behavior. Use Mermaid flowchart LR and link
boxes to the same file diffs as the table with click Node href "URL".
See CONTRIBUTING.md for a copyable example. -->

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
