# Architecture and protocol (v0.1.5)

## Components and boundaries

```
Stream Deck / Loupedeck / any Companion surface
                |
      Bitfocus Companion (module)
       Node.js 22.8+ (22.x) / CommonJS
                |
   HTTP + HMAC-SHA256 over trusted LAN
           default TCP 17992
                |
       Native Go Windows listener
       -- validation and replay guard
       -- Windows SendInput and Shell APIs
       -- app/session lifecycle + tray
                |
         Active Windows desktop

Local browser (on Windows PC only) -> 127.0.0.1:17993 -> settings/status UI
```

The Companion module is independent of any other listener/module. It can run on a different machine from Windows. No cloud account, Python interpreter, or arbitrary shell action is needed.

## Protocol

Requests:
- `GET /v1/status` (signed session JSON or empty legacy body), returns JSON with `ok`, `version`, `platform` and `input_sessions` when paired.
- `POST /v1/command` (UTF-8 JSON), returns `{"ok":true}` when the listener's action function returns no error. **This does not guarantee a spawned application fully initialized.**
- Both endpoints require the same signed authentication headers and a matching trusted TCP peer IP.

Headers:
- `X-OCL-Timestamp`: Unix epoch seconds (decimal), accepted within approximately ±60 seconds.
- `X-OCL-Nonce`: 16 cryptographically random bytes, lowercase hexadecimal (32 characters), not previously seen in the replay cache.
- `X-OCL-Signature`: lowercase hexadecimal HMAC-SHA256 signature (64 characters).

Signature input: construct a single UTF-8 string with each value separated by a newline (`\n`), **no trailing newline**:

```
METHOD
URL_PATH
TIMESTAMP
NONCE
HEX_SHA256(raw_request_body_bytes)
```

Compute `hex(HMAC_SHA256(pairing_key_bytes, UTF8(payload)))`, where the pairing key is exactly 32 raw bytes represented as 64 hexadecimal characters in settings. For status, hash the exact JSON request body, or zero bytes for a legacy check. The server checks the source IP, method, request size (maximum 8192 bytes), signature in constant time, timestamp validity, and nonce uniqueness. Replay entries are retained for two minutes and survive settings saves and in-process restarts. Full process exit clears them; this is not persistent replay protection.

This is **HTTP without TLS**. The signature is not encryption. Only deploy on a trusted LAN or private overlay with firewall access restricted to the Companion host.

## Commands

All commands are JSON with a `type` field. Unknown fields are rejected. The following examples show legacy request shapes. In a negotiated input session, also include the active `session_id` on hotkey, key_down, key_up, click, mouse_down, mouse_up and release_all. Each line is a separate request.

```jsonl
{"type":"hotkey","keys":"CTRL+SHIFT+F23"}
{"type":"hotkey","keys":"CTRL+LBRACKET","keyboard_mode":"physical"}
{"type":"send_text","text":"Čakovec\n123 + 🙂","enter":false}
{"type":"key_down","keys":"CTRL+F13"}
{"type":"key_up","keys":"CTRL+F13"}
{"type":"release_all"}
{"type":"num_lock","mode":"off"}
{"type":"click","button":"left"}
{"type":"mouse_down","button":"left"}
{"type":"mouse_up","button":"left"}
{"type":"move","dx":10,"dy":-10}
{"type":"scroll","axis":"vertical","steps":-1}
{"type":"open_url","url":"https://example.com/"}
{"type":"open_file","path":"C:\\Windows\\notepad.exe","args":""}
```

- `send_text` accepts nonempty Unicode text without NUL. The module resolves Companion variables and checks the serialized byte limit. The listener batches UTF-16 down/up pairs with KEYEVENTF_UNICODE and uses Return for CRLF, LF, CR and optional trailing Enter. No clipboard access.
- `keyboard_mode` on hotkey/key_down/key_up defaults to standard and is omitted on legacy requests. Physical uses Set 1 US positions with KEYEVENTF_SCANCODE, zero VK and applicable extended flags. See `listener/physical.go`.
- Wheel values: integer `-20..-1` or `1..20`; `0` is rejected. One step maps to 120 Windows wheel units.
- Move values: each signed integer `-10000..10000`.
- `num_lock` modes: `toggle`, `on`, `off`.
- Mouse button: `left`, `right`, `middle`.
- URL: absolute `http`/`https` only, maximum 2048 characters.
- File path: nonempty, maximum 1024 bytes, no CR/LF/NUL; arguments maximum 1024 bytes. Executable/argument launching includes interpreters and registered URI handlers; the paired host has broad user-session execution authority, not an application allowlist.
- Key strings: `+`-separated supported key identifiers from `listener/keys.go`, max length 100. See module `src/keys.cjs` for dropdown choices.

## Windows UI, settings, and process lifetime

- UI is served only on loopback `127.0.0.1:17993`; it is not the remote-control API.
- All dashboard routes validate that exact authority and any Origin. `/ui/` requests also require `X-OCL-Local-UI: 1`; cross-site requests are rejected, including state reads.
- Network settings, rotation and restart are serialized. A new endpoint is bound and the candidate settings persisted before activation; failed persistence closes only the prepared endpoint. Rotation persists the new key before installing it in memory.
- `OpenCompanionListener.exe` starts quietly and places a native icon in the tray; browser dashboard opens only when requested.
- Tray: Open GUI, Restart Listener, Exit. Restart rebinding affects API port while leaving local UI/tray alive.
- Per-user HKCU Run startup is opt-in; launching at Windows sign-in does not create a Windows service.
- Settings live at `%LOCALAPPDATA%\OpenCompanionListener\settings.json`. This contains a private pairing key and **must never be committed**.
- The local UI rotates the pairing key. Update the Companion connection after rotation. Network and automation drafts have separate last-saved snapshots. Discard restores the corresponding snapshot in the browser without a POST.

### Held inputs

The module offers `input_sessions: true` in signed status JSON. When supported by the listener, press/hold/release and `release_all` carry the same `session_id` inside the signed command. Superseded IDs and missing IDs on a negotiated session are rejected. Older peers retain legacy command shapes and cannot provide equivalent per-command attribution. Status cadence is unchanged.

Under the settings lock, holds own successful downs by chord and physical slot. Shared keys retain their original injection method. Matched releases drop one chord, taps borrow held modifiers, and cleanup walks acquisitions in reverse. The listener checks GetAsyncKeyState before acquisition and uses transient WM_INPUT notifications on the existing tray window to give way to physical input. This is best effort. Each release has up to three synchronous attempts. Failed entries remain available for retry. Cleanup logs counts. Dashboard POST `/ui/release` has the same local-only request protections as dashboard settings.

### Automations

Only local dashboard POSTs to `/ui/automations` (replace list) and `/ui/automations/test` (one draft) accept automation definitions. The Run now button submits a draft immediately. Each of `startup_delay`, `first_delay` and `reconnect_delay` is an integer from 0 through 300 seconds. Missing fields inherit the legacy `delay`, including for unchecked triggers. Explicit zero wins. The next settings save writes the new form. Pending startup has priority over simultaneous first connection. Settings are persisted before activation. Empty or absent lists disable automatic execution. No new remote endpoint or polling. The listener claims the dashboard port before scheduling startup. Only accepted, authenticated GET status requests renew a 20-second deadline. One controller session is tracked across sockets.

Every 6.5 seconds the module sends a JSON body on the existing GET with explicit Content-Length. Its `session_id` is 16 random bytes encoded as lowercase hex. `started_ms` is the module initialization time in Unix milliseconds. `sequence` starts at 1 and increases for each check. All three are covered by the existing body digest and HMAC. The listener accepts empty bodies from older modules. Use a direct connection since proxies may drop GET bodies.

Companion 5.1.3 build 10036 queues a stop on disable and a new module initialization on enable (Instance/Controller.ts and Instance/ProcessManager.ts). Initialization creates the identity even for an existing connection. A settings update retains it. The first accepted check in the listener process uses the first-connection trigger. A different ID with a strictly newer start time immediately cancels old connection timers and schedules reconnect triggers once. Startup timers remain independent. Within a session only increasing sequences renew the deadline. The latest accepted identity and sequence survive timeout in memory. An outstanding startup run takes priority over an overlapping connection trigger. The first connection within 20 seconds of startup dispatch also skips that duplicate run. An empty legacy check cannot renew an active identified session. Controller time must advance between initializations. Tied or older start times are ignored to prevent oscillation.

Changing the endpoint, trusted peer or pairing key invalidates the session. Expiry cancels connection timers, with a second deadline check at dispatch. See [operator behavior](../README.md#automations) for deduplication and process limits.

## Companion module design

- `src/main.cjs`: registration of actions, settings, and connection-status checks.
- `src/transport.cjs`: HMAC signing and HTTP connection pooling.
- `src/keys.cjs`, `src/windows-tools.cjs`: dropdown choices.
- `src/presets.cjs`: 38 optional presets, never automatically mapped to the user's grid.
- `src/upgrades.cjs`: action migration from previous module versions. Must remain compatible with old stored config until explicitly deprecated and documented.
- `@companion-module/base` is the only external runtime module dependency.
- Release TGZs start with explicit `pkg/` and `pkg/companion/` directories, include `pkg/companion/manifest.json`, bundle the runtime dependencies and import through Companion's Modules page. End users do not install Node.js or npm; source builds are documented separately in [DEVELOPMENT.md](DEVELOPMENT.md).
- Base 1.13.6 is pinned and its transitive dependencies are locked. Source API 1.13.0 targets Companion 4.1 or later with Node 22. The official builder records API 1.13.6 and entrypoint `../main.js` in the shipped manifest. The host must also support package import. See [installation](COMPANION-INSTALL.md).
- HTTP responses are capped at 8192 bytes; aborts/errors reject requests and a 3.5-second overall deadline also bounds continuously streaming peers and socket queueing.
- Success logs say `OS accepted`: SendInput/ShellExecute acceptance is not evidence that a launched GUI initialized or completed a task. Remote launch commands do not track completion. Local automations separately report process start and exit when a handle is available.

## Future Linux (not implemented)

Share transport/configuration and command semantics, then build a separate OS adapter. X11 XTEST and Wayland RemoteDesktop/libei require different permission/session handling. Linux window focus/input may not match Windows behavior. Do not implement root-owned `/dev/uinput` injection by default. Update documentation and test matrices before advertising Linux support.
