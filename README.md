# Open Companion Listener v0.1.5

**Control your Windows PC using Bitfocus Companion, Stream Deck, or any other Companion-compatible control device.**

Open Companion Listener is a free, open-source Windows application that lets [Bitfocus Companion](https://bitfocus.io/companion) type text, press keys, control the mouse and open programs on your PC. The listener runs in the Windows system tray. Companion can run on the same PC or another computer on your trusted network.

No subscription, account, cloud service or VICREO installation is required. The project is [MIT licensed](LICENSE).

![Open Companion Listener dashboard in an earlier version](https://github.com/user-attachments/assets/6da70034-3ae5-4462-8339-6f7085c11d63)

*Earlier dashboard shown. In v0.1.5, look for Automations in the sidebar and Release all held inputs on the dashboard.*

## 📥 Downloads

Most users need **the first two files**. Use Windows 10 or 11 x64 for the listener. For Companion, use a version with module package import and the Node 22 module runtime (API 1.13, Companion 4.1 or later). The owner tested import with Companion 5.1.3.

| File | What to do with it |
| --- | --- |
| [Windows application (ZIP)](https://github.com/ninoleto/OpenCompanionListener/releases/download/v0.1.5/OpenCompanionListener-v0.1.5-Windows-x64.zip) | Extract on the Windows PC you want to control. |
| [Companion module (TGZ)](https://github.com/ninoleto/OpenCompanionListener/releases/download/v0.1.5/community-openlistener-0.1.5.tgz) | Import directly into Companion. Leave it compressed. |
| [Source code (ZIP)](https://github.com/ninoleto/OpenCompanionListener/releases/download/v0.1.5/OpenCompanionListener-v0.1.5-Source.zip) | For developers. |
| [Build information](https://github.com/ninoleto/OpenCompanionListener/releases/download/v0.1.5/BUILD-INFO.json) | Check the source revisions and executable hash. |
| [SHA-256 checksums](https://github.com/ninoleto/OpenCompanionListener/releases/download/v0.1.5/SHA256SUMS.txt) | Verify both ZIPs, the TGZ and build information. |

The EXE is unsigned. To check a download, open PowerShell in your download folder and run the following command. Compare the hash with the matching filename in `SHA256SUMS.txt`. Repeat with the TGZ filename. Stop if a hash differs.

```powershell
Get-FileHash -Algorithm SHA256 .\OpenCompanionListener-v0.1.5-Windows-x64.zip
```

[Upgrading from v0.1.4?](#upgrade-from-v014) Back up first and keep your existing connection.

## 🚀 First setup

### 1. Start the Windows listener

1. Extract the Windows ZIP into a permanent folder. Run **OpenCompanionListener.exe** as your regular Windows user.
2. Find the icon near the clock. Check the hidden icons arrow if needed. The listener starts quietly without opening a browser.
3. Right-click the icon and choose **Open GUI**, or double-click it. You can also open `http://127.0.0.1:17993/` **on this Windows PC**. Closing the browser leaves the listener running. Use the tray menu to restart the listener or exit.
4. Open **Settings**. **Start with Windows** is optional. Enable it only once the EXE is in its permanent location.

### 2. Connect the two computers

Use **Settings → Network & security**. If everything runs on one PC, the defaults work. For a second computer, use the actual IPv4 addresses of the two devices.

| Setting | Same PC | Separate computers |
| --- | --- | --- |
| Listener → Listen IP address | `127.0.0.1` | Windows PC's private IPv4 address |
| Listener → Trusted Companion server IP | `127.0.0.1` | IP of the computer running Companion |
| Companion → Listener IP address | `127.0.0.1` | Windows PC's private IPv4 address |
| Port in both places | `17992` | `17992` or the same custom port |

Select **Save network settings** after editing. On a network, restrict inbound TCP access to that API port to the Companion host in Windows Firewall. The dashboard port `17993` stays local. Never forward either port to the internet.

In **Settings → Companion pairing**, copy the pairing key. Treat it as a password. A paired controller can run programs and send input with your Windows account's permissions. Commands are signed but travel over unencrypted HTTP. Use a trusted LAN or private overlay and read [Security](SECURITY.md) before pairing.

### 3. Import the module and try a button

1. Open Companion's web interface on the computer running Companion. Select **Modules → Import module package** and choose `community-openlistener-0.1.5.tgz`. No separate Node.js, npm or developer folder is needed.
2. In **Connections**, add **Community → Open Companion Listener**. Enter the listener IP and API port from the table, paste the key and save. Wait for the connection to show **OK**.
3. Add **Send Text** to a spare button. Enter `Hello!` and leave the final Enter off. Focus an empty document on Windows and press the button.

For more detail, see the [Companion installation guide](docs/COMPANION-INSTALL.md).

## Upgrade from v0.1.4

1. Export your Companion configuration. Keep a private backup of the full Companion data, the previous EXE and TGZ, and `%LOCALAPPDATA%\OpenCompanionListener\settings.json`. Backups can contain secrets.
2. Exit the old listener from its tray menu. Extract the new Windows ZIP and run the new EXE under the same Windows account. Check the previous network and pairing settings. If the EXE moved, update **Start with Windows** by switching it off and back on if you used it.
3. Import the new TGZ under **Modules**. **Keep the existing connection and label.** Select version **0.1.5** for that connection if needed. This preserves the connection used by your saved buttons.
4. Verify the connection, restart Companion and test a few existing buttons before relying on them. Existing keyboard actions default to Standard. The 38 presets remain optional and no scripts are enabled automatically.

## 🎛️ Using the controls

### Send Text

Type or paste multiple lines in the action. You can insert Companion variables using its variable picker. For example, if you have a custom variable called `speaker`, try `Welcome, $(custom:speaker)!`. Companion substitutes the value when you press the button.

The listener sends Unicode to the focused control without using the clipboard. Try `Čakovec, Đurđevac, Šibenik — 123 + €`. Each line break presses Enter. **Press Enter after sending** adds another Enter, which can submit a form or send a chat message. Check focus first.

If the application inserts suggestions or changes the text, disable its autocomplete and retry. The owner reported successful Unicode and multiline entry in Word, WordCraft and Notepad++ with autocomplete disabled. The entire signed command body is limited to 8,192 UTF-8 bytes after variable expansion and JSON encoding. Split long text across actions.

### Keys and shortcuts

Use **Press** for a complete keystroke. To hold a key, put **Hold** on button press and **Release** on button release with the same keys and keyboard mode.

- **Shortcut builder (Recommended)** lets you check Ctrl, Shift, Alt or Windows and choose a key. For Ctrl+Shift+S, check Ctrl and Shift and select S.
- **Manual entry (Advanced)** accepts key names joined by `+`, such as `CTRL+C`, `CTRL+SHIFT+S` or `ALT+TAB`. Use names like `LBRACKET` and `NUMPAD_ENTER` for special keys.
- **Standard (Recommended)** sends Windows virtual keys. Start here for existing shortcuts.
- **Physical key position (Advanced)** uses US keyboard positions. On a Croatian layout, the US Y position between T and U can produce Z. The US left bracket is the key immediately to the right of P. Generic modifiers use the left position. Use Standard for Pause and Numpad Separator.

Physical mode leaves the Windows layout unchanged. **InDesign and UEFN shortcuts still depended on the active layout in owner testing.** Test the exact shortcut in your application. For text entry, use Send Text.

### Releasing held inputs

Use **Release all held inputs** on the Windows dashboard or add the action to a Companion button. If Companion is offline, use the dashboard. The listener tracks its own held keys and mouse buttons. Shortcuts that share a modifier keep it down until the last matching release.

Cleanup also runs after a confirmed disconnect, session replacement, endpoint or pairing change, listener restart or graceful exit. Network loss can take 20 seconds to confirm. Windows restrictions, unavailable device notifications, simultaneous physical input or forced termination can prevent recovery. Check **Activity** for remaining inputs and retry if necessary.

### Mouse, programs and presets

Click, hold or release the left, right or middle mouse button, move the pointer, or scroll horizontally or vertically by 1–20 steps. Use **Reverse** to change direction. Num Lock has its own action. Other actions open applications, files, folders, web addresses, Windows Settings and Control Panel pages.

Under **Presets**, choose the connection and drag any of the 38 buttons onto your own pages. Categories cover Windows, Chrome, Editing, Mouse and Settings. Keyboard presets act on the focused window.

## Automations

On the Windows PC open **Open GUI → Automations → Add script**. Enter a trusted, full local path, such as `C:\Scripts\Example.ps1`, and optional arguments. Select **Enabled** and choose when the file should run. Each trigger has its own **0–300 second delay**. Type a value or tap or hold **−** and **+**. A disabled trigger keeps its delay.

| Trigger | When it runs |
| --- | --- |
| Listener startup | When the listener process starts, even if Companion is offline. A tray restart of the API does not repeat it. |
| First Companion connection | Once on the first authenticated status check after the listener starts. |
| Reconnection | When the controller starts a new session, including a quick disable and re-enable, or returns after a confirmed network interruption. |

Regular checks do not repeat scripts. After 20 seconds without a valid check, the listener cancels pending connection runs. A replacement session cancels the previous session's pending runs and starts the reconnection delay. A pending startup run takes priority. A first connection within 20 seconds of startup dispatch also shares that run.

- **Save automations** applies the list. Saving changes to an entry or removing it cancels its pending run. Already running processes continue.
- **Discard changes** restores the last saved entries without running a file or writing settings. Network settings have their own Save and Discard controls. Each section keeps its own draft. Failed saves leave edits in the tab.
- **Run now** starts the current entry immediately without saving, even if disabled. Confirm the file and arguments first. Check **Activity** by filename. Process start or exit alone cannot confirm the script's downstream result.

EXE files run directly, BAT through cmd.exe, PS1 through PowerShell 7 in its standard installation or Windows PowerShell, and AHK through the installed Open association. Execution policies apply. BAT arguments can contain shell commands. Use only files and arguments you trust.

**Prevent overlapping execution** tracks the process launched for that entry during this listener session. A launcher may exit early, detach another process or return no process handle. External scripts handle their own feedback updates.

## Troubleshooting and rollback

| Problem | Try this |
| --- | --- |
| No window appeared | Check the tray and hidden icons. Open the dashboard on the listener PC. |
| Import fails or an older module loads | Import the original TGZ, check the selected version and look for a duplicate developer copy. See [module troubleshooting](docs/COMPANION-INSTALL.md#import-and-connection-problems). |
| Connection fails | Check both IPs, API port, firewall, pairing key and clocks. After rotating the key, update the Companion connection. |
| Input is missing or goes to the wrong place | Focus a normal, unlocked Windows application. Windows can block input to elevated or protected windows. Disable autocomplete for text tests. |
| Script did not run | Check Enabled, trigger, delay, saved state, file association, interpreter and Activity. Test a trusted file with Run now. |

To roll back, exit the listener and restore the previous EXE and matching settings backup. Restore the prior Companion module and matching configuration backup together. Verify the connection and existing buttons before returning to use. See [rollback details](docs/COMPANION-INSTALL.md#rollback).

## 🛠️ Project and support

[Report an issue](https://github.com/ninoleto/OpenCompanionListener/issues) with versions and steps to reproduce. Remove keys, private addresses and sensitive text. For security reports, follow [SECURITY.md](SECURITY.md).

- [Changelog](CHANGELOG.md) · [Validation and limitations](docs/VALIDATION-v0.1.5.md) · [Smoke checklist](SMOKE_TEST.md)
- [Development](docs/DEVELOPMENT.md) · [Architecture](docs/ARCHITECTURE.md) · [Contributing](CONTRIBUTING.md) · [Release guide](docs/RELEASING.md)
- [MIT license](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Agent instructions](AGENTS.md) · [Development handoff](HANDOFF.md)

### 🤖 AI-assisted development

Open Companion Listener is a human-directed, vibe-coded project developed with extensive assistance from ChatGPT and OpenAI Codex. The creator directs development, tests the software and maintains the project. AI tools help write, debug and document it. Review, testing and bug reports remain important.

**Free. Local. Open source. AI-assisted.**
