# Settings

This page explains each tab in **Settings** and who can use it.

To open Settings, select your email at the bottom of the sidebar, then select **Settings**. The tabs are grouped under **Preferences**, **Administration** and **Server**. Everyone can use the **Preferences** tabs and **Info**. The other tabs are for admins, except **Your name** in **Users**. Other users see a short note instead, and **Usage** is hidden from them.

Project settings, such as secrets and sharing, are separate. See [Projects](01-projects.md#open-project-settings).

## Preferences

### Appearance

- **Color theme:** choose **System**, **Dark** or **Light**. **System** follows your device.
- **Text size:** choose **Small**, **Default** or **Large**. Each device keeps its own size.

### Notifications

Remote can send push notifications to this device when an agent asks you a question, when a turn finishes or fails, and when an app finishes work while you are away.

1. Select **Turn on for this device**.
2. Allow notifications when your device asks.
3. Select **Send a test** to check it works.

Turn notifications on once on each phone or computer. Remote sends nothing while you are looking at that chat. On an iPhone or iPad, first add Remote to your Home Screen (**Share → Add to Home Screen**) and open it from there.

### Security

- **Password:** if you sign in with a password, change it here and select **Change password**.
- **Two-factor authentication:** select **Set up two-factor authentication**, scan the code with an authenticator app, enter the code and select **Confirm**. Save the recovery codes. Remote shows them only once. Select **Regenerate codes** to get new ones.
- **Alert on depleted recovery codes:** warns you when you are running low on recovery codes.
- **Single active session:** signing in on a new device signs you out everywhere else.
- **Sign-in history:** keeps a list of devices and places that signed in to your account.

## Administration

### Harnesses

Connect agents and save accounts. See [Agents and accounts](03-agents-and-accounts.md).

### Usage

See how many tokens and runs your server used. Choose a **Period** and **Group by** **Project**, **User**, **Provider** or **Model**. **Plan limits** shows how much of each connected subscription is left. You can also [use a limit reset](03-agents-and-accounts.md#use-a-limit-reset) there. If the numbers look wrong, select **Rebuild usage ledger** to recount them from chat history.

Each project's **Info** tab also shows its usage this month.

### Users

Under **Your name**, enter what people should see under your messages instead of your email, then select **Save**. Clear it to show your email again. Everyone can set their own name.

People other than the admin sign in with Google. Set that up before you add anyone.

1. Under **Google sign-in for users**, follow the steps to create an OAuth client in Google Cloud. Add the redirect URI that Remote shows.
2. Paste the **Google client ID** and **Google client secret**, then select **Save Google sign-in**.

![Settings → Users with Google sign-in set up and a list of users with their roles and harness accounts](../assets/screenshots/settings-users.webp "Settings → Users.")

To add a person:

1. Enter their email, choose a role and select **Add**.
2. Select **Harness accounts** under their email, tick the accounts they may use and select **Save accounts**.
3. Tell them to open Remote and select **Sign in with Google**.

The base roles are **admin** and **member**. You can also pick a custom role from **Permissions**. To change a role later, use the role menu next to the person. To remove someone, select the remove button and confirm **Remove user**. They lose access at once.

The admin account created at setup signs in with its email and password, not with Google.

### Permissions

Fine-tune what people may do.

- **Roles** are named sets of allow and deny rules. Select **Create role** to add one.
- **Role bindings** give a role to a person, for the whole server or for one project.
- **Assignments** allow or deny one permission for one person.

The built-in **member** role applies to every user who isn't an admin and has no other role.

### Audit log

See who signed in, changed projects, read Variables, ran agents and changed settings. Filter **Action** by `project.secret.protected.` to see who added or updated a Secret (`set`) or removed one (`delete`). The audit log skips views of the Secrets list and all gateway requests, including refused requests.

Filter by **Project ID**, **Actor**, **Action**, **From** and **To**, then select **Apply filters**. Use the export button to download the entries.

## Server

### Applications

Add apps to the server and install them. See [Use apps](../01-overview/03-using-apps.md). You can also open this tab with **Applications** in the sidebar.

### Email

Set up the mail account your server uses to send email.

1. Choose **Gmail** or **Custom SMTP**.
2. For Gmail, enter your **Gmail address** and an **App password**. Google only offers app passwords when 2-Step Verification is on. For Custom SMTP, enter the **Host**, **Port**, **Security**, **Authentication** and sign-in details.
3. Enter the **Sender address** and select **Save email settings**. Remote checks the connection before it saves.
4. Enter an address and select **Send test email**.

Select **Remove** to delete the settings.

### Updates

See which version you run and install new releases.

1. Select **Check for updates**.
2. Read the release notes.
3. Select the install button. For a small update it reads **Deploy** and the version. Remote restarts and reconnects by itself. For a larger update it reads **Update infrastructure to** and the version. Remote can be offline for a few minutes.

The sidebar shows **Remote update available** when a release is ready. App updates appear here too. For updates from the server's command line, see [Updates](../03-self-hosting/02-updates.md).

### Info

See details about your server, such as its address, version, uptime, and CPU, memory, disk and network use.
