# Open Companion Listener 0.1.5

Free, open-source desktop control for Windows via Bitfocus Companion.

Requires Companion 4.1+ with API 1.13/node22 support. Install `community-openlistener-0.1.5.tgz` through **Modules → Import module package**. Companion supplies the runtime; no separate Node.js or npm installation is needed. Export your configuration before upgrading and keep the existing connection and buttons.

1. Install and run the Windows x64 listener on the controlled PC. It starts in the system tray without opening its dashboard.
2. Right-click tray icon → **Open GUI**; configure the Windows Listen IP and Trusted Companion server IP. API default port is `17992`.
3. Copy the pairing key into this Companion connection (treat the key as a secret).
4. Restrict Windows Firewall inbound TCP 17992 to the Companion host's IP. Never expose the port on the public Internet.
5. Use the action builders for keyboard shortcuts, mouse wheel scrolling and Windows Settings / Control Panel utilities.
6. Optional ready-made buttons are available in **Presets → Open Companion Listener**. Drag them to any surface button.

## Actions

**Send Text** expands Companion variables at execution. It sends Unicode without changing the clipboard. Line breaks press Enter, and the optional final Enter adds one more. Keep the full JSON under the 8192-byte limit. Text is excluded from module and listener logs but travels in clear HTTP. Check focus first.

Keyboard mode defaults to **Standard (Recommended)**. Use **Shortcut builder (Recommended)** for common combinations or **Manual entry (Advanced)** for custom combinations. **Physical key position (Advanced)** sends US key positions. US Y can produce Z on a Croatian keyboard. Use matching modes for Hold and Release. Pause and Numpad Separator need Standard. InDesign and UEFN shortcuts still depend on the active layout. Some applications ignore injected input.

For manual shortcuts, join key names with +, for example CTRL+C, CTRL+SHIFT+S or ALT+TAB. Use matching Hold and Release actions. The **Release all held inputs** action and Windows dashboard button clear listener holds. Automatic cleanup also runs on disconnect, replacement sessions, listener restart, connection settings changes and graceful exit. Windows may block input. Check Activity and retry if necessary.

Configure optional local scripts from **Windows dashboard → Automations**. Only authenticated status checks trigger connection events. With the matching listener, re-enabling a connection creates a new session and starts the reconnect delay immediately. Network interruptions still use a 20-second timeout. Give each trigger its own delay (0–300 seconds). Run now starts the current entry without saving. External scripts manage their own feedback.

Keyboard Press/Hold/Release shortcut actions use Ctrl/Shift/Alt/Windows checkboxes plus a key dropdown. Advanced shortcut text is supported for uncommon combinations. Single Key actions include F1–F24, numpad and navigation keys. Num Lock is a separate state action.

Mouse wheel: choose direction with Reverse, speed with a 1–20 slider, axis Vertical/Horizontal. An advanced mode retains old signed values/expressions; zero, nonintegers and magnitudes above 20 are rejected. File/URL open actions use native Windows Shell.

Existing v0.1.2 actions are upgraded using the module's included upgrade script. Export your Companion configuration before updating an existing installation.

## Status and security

The API requires HMAC-SHA256 authenticated commands, timestamps, nonces and a trusted source IP. Payloads are not encrypted. Use private networks only. Executable/argument launching includes interpreters; pairing gives the host desktop-user execution authority. OS acceptance of a launch does not prove its downstream task completed.
