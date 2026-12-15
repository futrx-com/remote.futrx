# The operating system for *AI agents.*

Remote runs Claude Code, Codex and other agents on your own server. Each project has its own files, apps and teammates. Start work on your laptop, close it and pick up the same chat on your phone.

- [Install Remote](02-quick-start.md) Set up your server and create your first project.
- [Join your team](../02-user-guide/01-first-run-and-sign-in.md#invited-user) Sign in to an existing server and find your work.
- [Add an app](03-using-apps.md) Browse websites, work with files or schedule a task.
- [Choose an agent](../02-user-guide/03-chat-and-agent-controls.md) Pick a tool and model for your next message.

## Try a weekly price report

Create a project called **price-watch**. A project gives your team a shared place to work. A chat is one conversation inside it.

**Research on your laptop.** Add [Browser](../02-user-guide/07-agent-browser.md) to the project. Open a chat, choose Claude Code and send this request with links to three pricing pages.

> Compare the monthly prices for a team of five. Record each price, currency, source link and date in prices.csv. Write a short report in report.md. Flag anything you couldn’t verify.

You can close your laptop after sending the request. The server keeps working while it’s online. If an agent needs your answer or a website asks you to sign in, you can step back in from another device.

**Check the numbers together.** [Invite a teammate](../02-user-guide/09-project-settings.md#sharing) to **price-watch**. Once the files are ready, they can open a second chat and ask Codex to check report.md against prices.csv. Both agents use the same project files.

**Schedule the next report from your phone.** Open the original chat. Use [Scheduled Tasks](../02-user-guide/09-scheduled-tasks.md) to check those pages every Monday. Confirm the time zone and the next run. Results come back to that chat.

## Decide what to share

**Working together?** [Add a trusted teammate](../02-user-guide/09-project-settings.md#sharing) in the project’s **Sharing** settings. Members can open the same chats and work on the same files. Share the file name and tell your teammate which part you’re editing.

**Showing a result?** For a running web app, [share an expiring preview](../02-user-guide/06-previews.md). For a report, send the finished file. Both options let you keep the rest of the project private.

**Starting work for a different client?** Create another project. Each project has its own Linux container, files and secrets. Members and agents inside the project can access those secrets. [Learn how project access works](00-philosophy.md).

## Explore more ways to work

- [Draft a newsletter, work with data or test a booking site](../02-user-guide/11-everyday-workflows.md)
- [Connect another agent account or model](../02-user-guide/10-global-settings-users-providers.md)
- [Create an app or add another agent](../dev/README.md)
- [Run and maintain a Remote server](../04-operations/09-deployment-and-operations.md)
- [Find a missing tool or troubleshoot a run](../02-user-guide/12-troubleshooting.md)
