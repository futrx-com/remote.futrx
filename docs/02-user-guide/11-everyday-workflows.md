# Everyday workflows

These examples use the same project across devices and agents. Start with a low-risk task and material you can share with your team. Add the [apps](../01-overview/03-using-apps.md) each task needs.

## Compare prices and share a report

1. Create a project called **Market research**. Install Browser and File Manager.
2. Open a chat with Claude Code. Provide the three public pricing URLs and ask, “Compare the monthly team plans. Record the currency, billing period, source URL and date checked. Save a spreadsheet and a one-page report. Flag anything you can’t verify.”
3. Open **Files** on your phone. Compare one row with its source. Ask the agent to separate annual discounts from monthly prices if it mixed them.
4. Choose Codex and ask it to check the totals against the saved spreadsheet. Explain which figures changed before distributing the report.

## Write a newsletter together

Attach the workshop notes in a new project chat. Ask “Draft a 150-word newsletter. Leave a question wherever the notes omit a date. Save it as Friday brief.md and keep it unpublished.”

Answer the agent's question from your phone. Ask a teammate to review the saved draft in the same project. After approval, send the finished copy through your usual channel.

## Run several agents in parallel

Give each task a chat and a separate output. For example, ask one agent to summarize survey responses and another to check the original data for duplicates. Use different accounts for simultaneous work if a shared subscription takes turns. When both finish, reconcile the findings in a third chat.

![Independent conversations in one workspace](../assets/screenshots/parallel-agents.webp)

Chats in one project share files, services and a browser profile. Avoid having two agents edit the same file or navigate the same browser at once.

## Switch provider without moving the project

Wait for the current agent to finish. Choose the next agent, account and model. Check its controls and tell it what to review. Try “Read the saved report and check every total against prices.csv. Put discrepancies in review.md. Leave the source files untouched.”

![Agent selection in the chat composer](../assets/screenshots/20-agent-switching-controls-15m15s.webp)

## Schedule a monitor and walk away

Install Scheduled Tasks. In your research chat, choose the scheduling skill and ask “Every Monday at 09:00 UTC, check the same three pricing pages. Report changes here and stop after six checks.” Verify the next run using the clock in the chat header. [Manage the schedule](09-scheduled-tasks.md) there.

## Give an agent a signed-in website

Open [Browser](07-agent-browser.md). Sign in yourself and complete any required verification. Ask the agent to continue in that window. Everyone with access to the project can use its saved sessions, so choose an appropriate account. Sign out of the website when done.

## Collaborate with another person

Ask an administrator to register your colleague, then add them under the project's **Sharing** tab. Agree on filenames and who edits next. If someone outside the team only needs to try a running web app, [share one preview](06-previews.md#share-one-preview).

## Build a new web application

1. In a separate project, ask “Create a booking page for a printmaking workshop. Show a waiting list when the final seat is taken. Use sample data and send me a private preview link.”
2. Open the [preview](06-previews.md). Reserve the last seat yourself. Check whether the waiting list appears and whether another visitor can overbook.
3. Send your observations back to the chat. Ask for a repeatable test before sharing the result.

![A running app beside its conversation](../assets/screenshots/live-preview.webp)

## Use a secret-dependent service

Add a narrowly scoped key in [Secrets](09-project-settings.md#secrets). Refer to it by variable name and ask “Check that the service responds. Show the status only, without printing credentials.” Restart processes that were already running when you added the value.

## Make a risky change with a recovery point

Ask the team to pause edits. Make a separate backup of important data. For tracked files, record the current branch and revision and save the intended changes. Review the result with [Git History](08-git-history-and-restore.md). Rewinding the chat leaves files unchanged.

## Recover an unresponsive project

Check **Info** for resource pressure. Stop an unnecessary process if you can. If the project remains unresponsive, warn teammates and choose **Settings → Force restart**. Verify files and services afterward. See [Troubleshooting](12-troubleshooting.md).

## Download a deliverable

Open the report link in chat or locate it under **Files**. Save the finished file to your device. Check folder contents for credentials and unrelated work before sharing an archive.

## Keep the laptop lightweight

Send work to the server and verify it has started. Close the tab if needed. The work can continue while the server is available, but an agent may wait for a question or approval. A queued draft needs its original browser tab. Use a schedule for later delivery.
