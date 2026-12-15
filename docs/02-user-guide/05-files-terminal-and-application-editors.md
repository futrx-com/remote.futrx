# Files, Terminal, and application editors

Ask your agent to save a report in the project and include its path in the reply. You can open the link from chat, find the file again through **Files**, or edit it with an installed app.

## Before you begin

Open a chat inside the project. [Install the apps you need](../01-overview/03-using-apps.md) under the project’s **Applications** tab. If an app is missing from **Available**, ask an administrator to add it to the server.

## Choose a tool

| You want to… | Use |
| --- | --- |
| Find a report, view an image or save a folder to your device | **File Manager** |
| Run a command or inspect a running process | **Terminal** |
| Edit project files in a browser | **Code Server** or another installed editor |
| Visit a website with the agent | [Browser](07-agent-browser.md) |
| View a web app running inside the project | [Previews](06-previews.md) |

## Browse and download files

1. Open **Files** in the chat header. Expand a folder or type at least two characters in **Search all files**.
2. Select a file to view it. Supported images, audio, video and PDFs open in Remote. Other files use an available app or save to your device.
3. Hover over or focus a row to save the file directly. A folder can be saved as one ZIP archive.
4. Choose **Refresh** if a recent change is missing.

Stopping File Manager hides the drawer. Your files stay in the project. See the [File Manager guide](https://github.com/futrx-com/remote-applications/blob/main/applications/f/file-manager/docs/usage.md).

## Open workspace links from chat

A link such as `/workspace/reports/weekly.pdf` opens the report. An editor that supports line and column numbers can receive a link such as `/workspace/src/app.ts:42:7`. Links must stay inside the project workspace.

## Run a terminal command

Select **Container terminal** in the chat header. Wait for **Connected** and check the folder before entering a command. Try `pwd` to print the working directory. Terminal normally starts in `/workspace` or the chat's folder inside it.

The shell runs as root inside the project container. Commands can affect everyone working there. A fresh terminal does not automatically inherit the saved agent login. See [Terminal usage](https://github.com/futrx-com/remote-applications/blob/main/applications/t/terminal/docs/usage.md).

## Open an application editor

Start the editor in **Applications** and open its action from the project chat. Code Server gives you a VS Code editor in a browser tab. Save a change there, then ask the agent to read the updated file before continuing.

## How the three paths meet

Files, Terminal, editors and agents share one workspace. Coordinate edits with other people and agents. Keep important files in `/workspace`. Files elsewhere in the container can disappear when Remote replaces it.

## Related documentation

[Workspace tools](../02-workspaces/05-workspace-tools.md) · [Git history and restore](08-git-history-and-restore.md)
