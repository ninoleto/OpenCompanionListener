# Open Companion Listener v0.1.5 verification

This record covers the local Windows x64 and Companion release inputs. The owner reported successful manual testing of the latest dashboard build and approved **release preparation**. Publication is a separate decision. See the [smoke records](../SMOKE_TEST.md) for individual reports and the checklist.

## Approved files

| Input | Original source commit | SHA-256 |
| --- | --- | --- |
| `OpenCompanionListener.exe` | `9735b7ebd904c0a9e5863b0e6afee044e6f26458` | `a9d3ab1ce2917a97f5fb87f1aa76f9562fffe53aca99f1d88587c59507dc7d14` |
| `community-openlistener-0.1.5.tgz` | `e99557d580492bfb80311adc17a7a2dc7d849702` | `936821185104c0aa144a6359ea6a739a0e3deaed5198ce02f25acd50562f7d8e` |

Both hashes match the final dashboard test directory and its build record. That candidate reused the module built for the preceding input safety test. The complete listener and module source trees still match their respective input inventories. The HELP inside the TGZ matches the committed module HELP. The expanded user instructions live in the [README](../README.md) and [installation guide](COMPANION-INSTALL.md).

The final `BUILD-INFO.json` identifies the source snapshot for both ZIPs as `sourceCommit`. The two `approvedBuilds` entries identify the original binary commits and build record hashes. Use `SHA256SUMS.txt` alongside the exact published files to check the ZIPs, TGZ and metadata. The EXE hash is inside the metadata and above. See [packaging procedure](RELEASING.md).

## Evidence and limits

- **Latest owner report.** Overall manual testing passed. The exact test matrix, OS builds, per-case results and runtime versions for this round were not supplied.
- **Earlier owner reports.** Corrected TGZ imported in Companion 5.1.3 and retained the connection settings. Send Text worked on Croatian and English layouts. Word, WordCraft and Notepad++ accepted Unicode and multiline input with autocomplete disabled. Physical mode reproduced key positions. InDesign and UEFN shortcuts still depended on the active layout. The external AHK script updated 11 variables. Both long disconnects and, after the session change, rapid reconnection passed. The owner also confirmed automatic mouse release on listener exit and the automation draft warning.
- **Automated regression checks.** Windows Go race suite passed 34 top-level tests and 20 subtests, including temporary process checks. Go vet passed with CGO enabled and disabled. All 34 Node tests, the installed-base manifest check and two TGZ layout regression tests passed. Isolated headless Chrome passed draft, save, discard, validation, warning, pointer, touch, keyboard and responsive layout checks using intercepted requests.
- **Packaging safeguards.** The original pair passed identity checks. Test copies with a changed EXE, TGZ, listener source or bundled HELP were each rejected. The Companion importer determines its path prefix from an explicit directory. The approved TGZ starts with `pkg/` and `pkg/companion/` and exposes `pkg/companion/manifest.json`. Its bundled runtime, help and license files passed the package validator.
- **Scope.** The existing listener occupied the dashboard port during preparation. The optional executable smoke tool was not launched against it. Simulated input, browser automation and owner reports do not establish exhaustive hardware, Windows, preset, interpreter or rollback coverage. No new antivirus result, remote CI run, independent public download or post-publication installation is claimed. Historical security scans belong to their original artifacts.

## Release package checks

The preparation run from `4d18560` passed before the final evidence update. Both ZIPs passed CRC checks and matched the full committed source inventory plus build information and, for Windows only, the approved EXE. The x64 GUI header, dashboard, icon, component versions, all six TGZ file hashes and raw directory headers matched. Streaming prefix removal found `companion/manifest.json`. All four checksum entries passed. The approved EXE and TGZ were compared as whole files.

The review found no accidental credentials, private settings, personal paths, external scripts, logs or generated development directories in the release inputs. The 64-character hexadecimal strings in documentation were reviewed as artifact hashes. Local Markdown targets and anchors resolved, and 11 existing external URLs returned HTTP 200. Checks on v0.1.5 release and tag links used the intended filenames and source paths. Public availability can only be verified after publication.

The intended tag target is the final release `BUILD-INFO.json` field `sourceCommit`, which includes this evidence update. Keep the final checksum list with those artifacts. Never substitute a preparation ZIP with different documentation or build metadata.

Preserve [v0.1.4 verification](VALIDATION-v0.1.4.md) and the [v0.1.3 audit](AUDIT-v0.1.3.md) as historical records. For rollback, restore the previous files and their matching private settings and Companion backups.
