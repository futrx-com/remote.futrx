# Git history and restore

Use **Git History** to inspect changes to tracked project files or revisit an earlier version. To explore a different reply while keeping the files as they are, [fork the conversation](04-prompts-context-and-conversation.md#fork-a-chat).

## Review changes

1. [Install Git History](../01-overview/03-using-apps.md) in a project containing a Git repository.
2. Choose **History** in the chat header. Select the repository under **Git repository**. Check the path and current branch.
3. Choose a commit to see what changed file by file. Expand a file to review added and removed lines.
4. Choose **Refresh history** if a teammate or agent has just changed something.

If **History** is missing, check that the app is running and the repository is under `/workspace`. Remote checks again when you reopen the chat and after agent runs.

## Return to an earlier version

**Switch changes the shared files for everyone in the project.** Pause other edits and record your current branch or revision before switching.

1. Choose the revision you need and select **Switch**.
2. If Git History shows **Dirty**, review the changes it proposes to save. The checkpoint includes tracked edits, deletions and new files Git does not ignore. Check for private data first.
3. Choose **Save checkpoint and switch** only when that list is safe. Note the checkpoint identifier, especially if you were already working outside a branch.
4. Inspect the result. Git now points at the selected version in detached HEAD. Your branch has not moved. Ask the agent to create a branch before you continue editing, or return to your original branch when done.

This restores a repository. It cannot restore chat messages, secrets, database contents, ignored files or external actions. Keep a separate backup.

## Related documentation

[Application guide and limits](https://github.com/futrx-com/remote-applications/blob/main/applications/g/git-history/README.md#use) · [Plan a recovery point](11-everyday-workflows.md#make-a-risky-change-with-a-recovery-point) · [Troubleshooting](12-troubleshooting.md#git-history)
