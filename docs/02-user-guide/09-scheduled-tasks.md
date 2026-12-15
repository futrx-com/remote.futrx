# Scheduled tasks

Have an agent come back to the same conversation later. A schedule can run while your laptop is closed. The Remote server and the Scheduled Tasks app need to be running.

## Schedule a weekly report

1. [Install Scheduled Tasks](../01-overview/03-using-apps.md) in your project. Check that the app is running.
2. Open the chat that should receive future results. Select **Skill set** and choose `scheduled-tasks`.
3. Give the agent the task, time, time zone and stopping point. For example, “Every Monday at 09:00 America/Toronto, compare this week’s spreadsheet with last week’s. Report changes here. If the file is missing, tell me. Stop after four runs.”
4. Check the task ID and timing in the reply. Open the clock in the chat header to verify the next run. Tasks are active as soon as they’re saved.
5. Return to this chat to review each report. Enable [notifications](10-global-settings-users-providers.md#notifications) on the devices where you want alerts.

For a one-time reminder give a full date, time and time zone. For recurring work use a named zone if you want the local time to follow daylight saving changes.

## Change or stop a schedule

| Clock action | Result |
| --- | --- |
| **Pause** | Stops future occurrences. A run already picked up can still finish. |
| **Resume** | Restarts an eligible paused schedule. Completed one-time tasks and exhausted schedules stay finished. |
| **Run now** | Requests a run in this chat. Check that it’s safe to repeat the work first. |
| **Delete** | Removes the task. To change its instructions or timing, delete it and ask for a replacement. |

Stopping the app pauses delivery for the project and preserves tasks. Starting it again can deliver one overdue occurrence. **Uninstalling deletes the schedules**. Reinstalling starts empty.

## If a task runs late

A busy chat waits for the current turn to finish. Missed intervals combine into one occurrence. The app allows up to 100 task definitions per installation and up to two scheduled agent turns at once across the server.

Members manage their own tasks. Administrators can manage tasks across the project. Each delivery checks the owner's access and uses provider quota. An interruption can cause a retry. For tasks that send or publish something, ask the agent to check whether it already happened before acting again.

See [how scheduled delivery works](../02-workspaces/06-scheduled-tasks.md) and [the app’s usage guide](https://github.com/futrx-com/remote-applications/blob/main/applications/s/scheduled-tasks/docs/usage.md).
