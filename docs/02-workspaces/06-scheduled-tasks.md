# Scheduled tasks

Use Scheduled Tasks when you want an agent to return to a conversation
later. After the app confirms the task, you can close your laptop. Remote
runs the job on the server and posts the result in that chat.

## Schedule a weekly report

1. Install and start **Scheduled Tasks** in the project. Open the chat that
   has the report and its source files.
2. Select the `scheduled-tasks` skill. Ask for the schedule, time zone and
   stopping point in one message.

> Every Monday at 09:00 UTC for four weeks, compare this week's prices with
> the previous report. Save a dated file and tell me what changed here.

3. Check the task ID, time zone, next run and limit in the reply. Open the
   clock in the chat to confirm that the task is active. Tasks start
   immediately once created, with the first delivery at the specified time.
4. Read the next result in this chat on any device. Use **Run now** only
   when you want an actual run. It uses the connected account's quota.

For one reminder, give an exact date, time and offset. Recurring schedules
use a five-field cron expression and an IANA time zone such as
`America/Toronto`. Ask for a maximum number of runs (`maxRuns`) or describe
the condition that ends the work.

## What happens at delivery

The app keeps its schedule on the server. At delivery, Remote checks the
owner's registration, project access and the target chat. The agent uses
that chat's settings and context. If the task needs the Browser app or an
external account, make sure it will still have access at the scheduled time.

| Situation | What to expect |
| --- | --- |
| The chat is busy | The task waits. Only one agent turn runs in a chat at a time. |
| Several jobs are due | Apps share a server-wide limit of two active agent turns. Each Scheduled Tasks installation can keep up to 100 task definitions. |
| You pause a task | Future runs wait. An occurrence already claimed or running can finish. |
| You stop the app and start it later | Saved tasks remain. Missed repeats are combined into one overdue occurrence. |
| A server interruption occurs | An interrupted run may be tried again. Ask the agent to check whether the intended action already happened. |
| You uninstall the app | Its tasks are removed. Reinstalling starts with an empty list. |

Members manage their own tasks. Administrators can manage tasks in the
project. To replace a schedule, delete its definition and request a new one.
A finished one-time task or a task that has reached its limit cannot resume.

## Further reading

- [Set up a task in chat](../02-user-guide/09-scheduled-tasks.md)
- [How apps start agent turns](../dev/installable-applications/25-application-agent-runtime.md)
- [Scheduled Tasks architecture](https://github.com/futrx-com/remote-applications/blob/main/applications/s/scheduled-tasks/docs/architecture.md)
