# Install the Companion module

Use the Windows listener and Companion module from the same v0.1.5 release. The controlled PC must run Windows 10 or 11 x64. Companion itself can run on a different supported computer. You need Companion with package import and the Node 22 module runtime (API 1.13, Companion 4.1 or later). The owner confirmed import on 5.1.3. The TGZ includes the module dependencies.

## First installation

1. Follow [Windows setup](../README.md#1-start-the-windows-listener). Right-click the Windows tray icon and select **Open GUI**. Open **Settings** and keep your pairing key private.
2. Download [community-openlistener-0.1.5.tgz](https://github.com/ninoleto/OpenCompanionListener/releases/download/v0.1.5/community-openlistener-0.1.5.tgz). Keep the file compressed. You do not need a developer folder, npm or a separate Node.js installation.
3. Open Companion's web interface on the computer running Companion. Select **Modules → Import module package**, choose that file and confirm. Check that the installed module is **Open Companion Listener 0.1.5**.
4. In **Connections**, add **Community → Open Companion Listener**. Enter the Windows PC's IPv4 address, API port and pairing key.
5. Save and wait for **OK**. Add **Press single key** with **A** to a spare button. Focus a blank document on Windows and press the button.
6. If desired, open **Presets**, choose the connection and drag selected presets to your pages. There are 38 optional presets. Importing the module does not populate your pages.

| Connection field | What to enter |
| --- | --- |
| Listener IP address | `127.0.0.1` for the same PC. Otherwise use the Windows network address configured as Listen IP address. |
| Listener port | The API port, normally `17992`. |
| Pairing key | Copy from **Windows dashboard → Settings → Companion pairing**. |

When using separate computers, set the listener's **Trusted Companion server IP** to the source IPv4 address of the Companion host. Restrict Windows Firewall to that host and TCP port. Use a trusted network. Open `http://127.0.0.1:17993/` only on the Windows listener computer for startup, security, automations and Activity. See [Security](../SECURITY.md).

## Upgrade from v0.1.4

1. Export Companion's configuration and take a private backup of its full data using the host's supported backup procedure. Exports may omit secrets. Keep the old Windows EXE, TGZ and a private copy of `%LOCALAPPDATA%\OpenCompanionListener\settings.json`.
2. Exit the listener from the tray. Extract the new Windows ZIP and run the new EXE as the same Windows user. Verify network settings, pairing and any enabled sign-in startup entry.
3. Import the TGZ under **Modules**. Keep the existing connection, label and buttons. If a version selector is available, choose **0.1.5** for that connection. Importing a package may leave the old version selected.
4. Check the connection status and existing buttons, including any Hold and Release pairs. Restart Companion and test again. Both upgrade scripts, the `community-openlistener` connection ID, published actions and presets remain in the module. Back up before trying new button types.

For a **v0.1.3 development-folder installation**, test on an isolated copy first. Preserve the old module and dependencies outside the discovery path. Stop the test instance and remove only its duplicated module from discovery. Restart, import the TGZ and select it for the same connection. Check saved actions and test rollback before changing a working installation. See the [historical runbook](ZORIN-VALIDATION.md) for the older source setup.

## Rollback

Exit the listener. Restore the previous EXE and its matching settings backup while the listener is stopped. Restore the prior Companion package or development folder and the matching Companion configuration/data backup using the host's restore procedure. New actions and settings may be unavailable in older versions. Restart both, verify the selected version and check the same buttons. Protect backups like the pairing key.

## Import and connection problems

- **Missing manifest or invalid module.** Use the intact v0.1.5 TGZ. Verify the [checksum](https://github.com/ninoleto/OpenCompanionListener/releases/download/v0.1.5/SHA256SUMS.txt). Do not import a ZIP or repackage the files. If testing an early local build, replace that package with the final TGZ.
- **Import option missing.** Use the local Companion interface and check that your version supports module imports.
- **Old module loads.** Check the connection's version selector and remove duplicate development copies from discovery after backing up.
- **Authentication fails.** Verify the two IPs, API port, pairing key and clocks. Rotating the key requires updating the Companion connection. Use a direct connection because proxies may drop status request bodies.
- **Unexpected input.** Focus the intended window. Try a plain editor and disable autocomplete. Review [keyboard modes](../README.md#keys-and-shortcuts) and [input cleanup](../README.md#releasing-held-inputs).

For developer builds, see [Development](DEVELOPMENT.md).
