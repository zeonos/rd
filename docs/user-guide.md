# User guide

How to use RD day to day. There are three ways in:

| | Use it for |
| --- | --- |
| **RD app** (Windows) | Everyday remote control: full keyboard, files, several sessions in tabs |
| **Browser viewer** (`https://rd.sfohosting.dk/web/`) | Quick access from any PC without installing anything |
| **Console** (`https://rd.sfohosting.dk`) | Managing the fleet: devices, scripts, schedules, updates, settings |

All three use the same account: username, password and authenticator code.

---

## The RD app

### Sign in

Start `RD.exe` and sign in with your username and password. You then enter
the 6-digit code from your authenticator app. The app keeps you signed in
until you choose **Sign out** under the account menu or in Settings.

![Sign-in screen of the RD app](images/design-signin.png)

### Find a device

![The RD app: locations on the left, devices on the right](images/app-devices.png)

- **Locations** on the left come from the console. **All devices** shows
  everything, and the counts show online/total.
- **Search** finds a device by name, ID, logged-on user or IP.
- A filled green dot means online. A hollow ring means offline.
- Select a device to see its details. Double-click it, or click **Connect**,
  to open a session.

There is no password prompt. The app uses the unattended access the device
reported to the server.

### In a session

![Session toolbar in the RD app](images/app-session-toolbar.png)

| Control | What it does |
| --- | --- |
| **Screen 1 / 2** | Switch monitor (shown when the device has more than one) |
| **Ctrl+Alt+Del** | Sends the secure attention sequence, for example to unlock a server |
| **Scale** | **Fit window** shrinks the screen to the window. **100%** shows real pixels and you scroll. |
| **Quality** | **Best**, **Balanced** (default) or **Fast** for slow links |
| **Sound** | **Off** (default) or **On** |
| **Direct / Relay** | How the session is connected: **Direct** to the device, or through the **Relay** server when it could not be reached directly, with the round trip in milliseconds. The dot is green under 80 ms, yellow under 200 ms, red above. |
| **More** | Transfer files, run a script on this device, lock the screen, reboot |
| **Disconnect** | Ends the session |

Each session opens in a tab, so you can work on several devices side by side.
Clipboard text is synced both ways while a session is open.

When a server has more than one person signed in (console plus Remote
Desktop), RD asks **Which session?** and lists each user with the kind of
session.

While connecting, a card shows the steps (finding the device, securing the
connection, signing in), so a stuck connection shows where it is stuck, and
whether it goes direct or through the relay. If the device does not accept
the saved access, **Password needed** asks for the device password for this
one connection. If the connection drops, **Connection lost** counts down to
the next automatic attempt; **Reconnect now** skips the wait.

### Settings

**Settings** (account menu) sets the scale and quality every new session starts
with, and shows your account, the server and this PC's ID.

![Settings in the RD app](images/design-settings.png)

### "Wrong password" after a device was reinstalled

A reinstall gives the device a new random unattended password. Builds up to
28 of the app try the password saved from your last connection first, so they
say "Wrong password". The browser viewer still works.

To fix it, clear the saved password on **your** PC, then connect again:

```powershell
powershell -ExecutionPolicy Bypass -File "$env:USERPROFILE\Downloads\clear-saved-password.ps1" -Id <device ID>
```

The script is in `scripts/clear-saved-password.ps1`. Leave out `-Id` to clear
the saved passwords of every device. From the build after 28, the app uses the
server's current password first, so this no longer happens.

---

## Browser viewer

Open `https://rd.sfohosting.dk/web/`, sign in, and click a device.

![Browser viewer: device list](images/web-devices.png)

![Browser viewer: session toolbar](images/web-session-toolbar.png)

- **Ctrl+Alt+Del**, **Scale** (Fit window / 100%), **Quality**, screen
  switching, and **Type text…** for pasting long text as keystrokes.
- **Clipboard:** text copied on the device lands on your clipboard
  automatically. To send your clipboard to the device, click **Send
  clipboard** once and allow clipboard access when the browser asks. After
  that, your clipboard is sent every time you come back to the tab.
- No file transfer or sound. Use the app for those.

The browser viewer connects through the relay over 443. Use it when the app
is not installed or a firewall blocks everything else.

---

## Console

Open `https://rd.sfohosting.dk`.

### Sign in and remember this browser

![Console sign-in with authenticator code and "Remember this browser for 30 days"](images/console-login-totp.png)

After the password, the console asks for your authenticator code. If you tick
**Remember this browser for 30 days**, this browser only asks for your password
for the next 30 days.

- Changing your password or authenticator ends every remembered browser.
- **Forget this browser** (top bar) ends it for the browser you are using.
- The RD app always asks for the code.

### Devices

![Devices list](images/console-devices.png)

The list shows every device in the selected location (and its sublocations):

- **Status:** online or offline. **Activity** shows when an offline device
  was last seen.
- **Storage:** free and total space for each fixed disk. Red means less than
  10% free.
- **Syncthing:** in sync, how far a server has come, or what is wrong. See
  [Syncthing](syncthing.md). The column appears once a device reports.
- **Health:** OK, or which check needs attention (antivirus, disks, Windows
  Update, restart). Hover for the details. See [Health](#health) below.
- **OS** and logged-on **User**. A **Server** tag marks devices that are
  always expected online.

Tick devices to **Run script**, **Restart or shut down** or **Move** all of
them at once. With nothing ticked, **Run script on location** runs on
everything in the selected location, and **Opening hours** sets when the
location's PCs are expected to be on (see [Fewer false alarms](#fewer-false-alarms)).

### Device page

Click a device to open its panel.

![Device details with Syncthing status](images/console-device.png)

- **Details:** ID, location, computer name, Windows, logged-on user, CPU,
  memory, public IP, client build, enrolled date.
- **Open in browser** starts the browser viewer. **Run script**, **Restart or
  shut down** and **Move** (to another location) act on this device.
  **Files** opens the [file browser](#file-browser).
- **Health:** each check with its status and detail.
- **Syncthing:** every folder and how far each other server has come.
- **Name, note and type:** a display name (shown everywhere instead of the
  computer name), a free-text note, and whether it is a PC or a server for
  offline alerts (by default Windows Server and Linux count as servers).

![Device variables and script history](images/console-device-history.png)

- **Variables:** values scripts get on this device, and where each comes from
  (this device, or a location). **Edit** changes the device's own values.
- **Script history:** every script, power action and update sent to this
  device, with the result, exit code, output and the values it ran with.

![Inventory and installed programs](images/console-device-inventory.png)

- **Inventory** (every 6 hours): manufacturer, model, serial number, Windows
  build, up since, pending Windows updates, reboot pending, disks, and a
  searchable list of installed programs.

### Health

Each inventory (every 6 hours, and a few minutes after the client starts)
is checked for:

| Check | Yellow | Red |
| --- | --- | --- |
| Antivirus | definitions 3+ days old | no antivirus, real-time protection off, or definitions 7+ days old |
| Disks | a disk reports Warning | a disk reports Unhealthy, or SMART predicts a failure |
| Windows Update | last update 35+ days ago, or none found | last update 60+ days ago |
| Restart | a restart has been pending 3+ days | pending 7+ days |

Defender is used when it is on; otherwise the antivirus Windows Security
Center knows about. A check that turns red sends an alert once.

### File browser

**Files** on the device page shows the PC's drives and folders without
starting a session. Click a folder to open it, type a path and press **Go**,
or use **Up**. **Download** saves a file to your computer, **Upload files**
puts files in the open folder (asking before replacing one), and you can
create folders and delete files or folders.

It runs as SYSTEM on the PC. While it is open the PC checks for requests
every 2 seconds, so the first answer can take up to 10 seconds and the rest
come quickly. Files up to 1 GB; they pass through the server and are deleted
there after an hour. File requests are not listed under Jobs.

### Jobs

![Jobs list](images/console-jobs.png)

Every script, power action and client update is a job. The list shows the
target and how many devices are done, failed or still waiting. Scheduled runs
carry a **Scheduled** tag.

![One job: output per device](images/console-job.png)

A job shows each device's result, exit code, the variables it got and its
output. Offline devices run the job when they come back, until the job's
deadline. **Cancel waiting devices** stops it for devices that have not
picked it up yet.

### Scripts, variables and schedules

See [Scripts](scripts.md) for the full guide.

![Scripts and schedules](images/console-scripts.png)

### Settings

![Account-wide device settings](images/console-settings.png)

Settings that apply to every device: clipboard, file transfer, audio,
keyboard and mouse, remote restart, terminal, TCP tunnelling, privacy mode,
idle disconnect and more. **Apply to** lets a location override the account
default. Devices pick up changes within about a minute.

### Updates

![Client builds and roll-out](images/console-updates.png)

1. Download `rd-windows-x64` from the green **Windows client** run in GitHub
   Actions.
2. **Upload** the zip, then **Roll out** the build.
3. Online devices update within minutes. Their RD service restarts, so open
   sessions drop for about a minute. Offline devices update when they come
   back.

The Builds table shows how many devices run each build. **Stop roll-out**
leaves every device on the build it has.

### Enrolment

![Enrolment tokens and locations](images/console-enrolment.png)

- **New enrolment token:** pick a location (or leave it empty so each install
  chooses), how many devices it may enrol, and how long it is valid.
- **Locations:** create, rename and delete. Use `/` for sublocations, such as
  `Branches/North`.

Install with the token as described in [Installing on Windows](install-windows.md).

---

## Alerts

With `ALERT_NTFY_URL` set on the server, your phone gets a push for:

- every console or app login, and login lockouts
- new enrolments
- a device offline for 10 minutes, and back online (for PCs, only while
  their location is open; see below)
- a health check that turns red
- failed jobs
- a disk with less than 10% free (once a day per disk)
- Syncthing out of sync for 4 hours, and back in sync
- schedules that skipped devices because a variable had no value

The limits are set in `/opt/rd/deploy/.env` (see [Runbook](runbook.md)).

### Fewer false alarms

PCs that are switched off at night and at weekends should not raise offline
alerts. Select a location and choose **Opening hours**: set the opening and
closing time per weekday (leave a day empty for closed; a closing time before
the opening time runs past midnight). Sublocations without their own hours
use their parent's.

For PCs in that location, an offline alert is sent only while the location
is open, and only once it has been open as long as the offline delay (so PCs
booting at opening time do not alert). At closing time a PC that is still
offline is forgotten quietly. Servers always alert. Set a device's type under
**Name, note and type** if the guess from Windows is wrong. Locations without
opening hours alert as before.
