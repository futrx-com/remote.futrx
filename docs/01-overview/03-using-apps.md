# Add apps to a project

Apps give you and your agents tools to use together. Start with the task you want to finish. You can add more tools later without moving your work to a new project.

## Choose a tool

| What you want to do | App | First thing to try |
| --- | --- | --- |
| Research a website that needs a sign-in | [Browser](../02-user-guide/07-agent-browser.md) | Open the site, sign in yourself and ask your agent to compare two pages. |
| Repeat a weekly report | [Scheduled Tasks](../02-user-guide/09-scheduled-tasks.md) | Ask for a Monday check and confirm the next run in the chat. |
| Read or save a finished report | [File Manager](../02-user-guide/05-files-terminal-and-application-editors.md) | Open Files and search for the name your agent gave you. |
| Run a command beside your chat | [Terminal](../02-user-guide/05-files-terminal-and-application-editors.md) | Run `pwd` to see the current directory. |
| Review changes or restore a file | [Git History](../02-user-guide/08-git-history-and-restore.md) | Compare two saved versions before changing the shared files. |
| Edit project files in a browser | [Code Server](../02-user-guide/05-files-terminal-and-application-editors.md) | Open the editor in another tab and keep your chat in view. |

[Browse Remote Apps](https://remote.futrx.com/apps/) for examples. The public directory shows what’s available. Install apps inside your own Remote server.

## Install apps from your server

1. Open the project that needs the tool.
2. In project settings, open **Applications → Available**.
3. Find the app and select **Install in project**. Review its settings and any listed permissions. Choose **Install**.
4. Check **Installed** for the result. Return to your project chat to use the app.

Apps can add a panel you open, a skill your agent uses or a service that works in the background. Some have no button in chat.

## If you can’t find an app

An administrator first makes an app available on the server. If you manage Remote, open **Settings → Applications → Marketplace**, find the app and choose **Add to server**. Then install it in the project that needs it.

For apps that support every project, an administrator can open **Settings → Applications → Installed**, expand the app and choose **Install globally**. Code Server installs per project. Check who will have access before choosing a server-wide installation.

If an installation fails, open the app’s progress or log to see what happened. Check the [troubleshooting steps](../02-user-guide/12-troubleshooting.md) before trying again.

## Use a tool your team already has

For example, a studio could add a panel that shows upcoming workshops and a skill that checks which sessions are full. The agent can use that information to draft a newsletter while a teammate reviews the dates.

Start with [Hello Remote](https://remote.futrx.com/apps/#hello-remote), a working example for developers. The [app tutorial](../dev/installable-applications/07-tutorial-build-an-application.md) explains how to turn your own tool into a Remote app.
