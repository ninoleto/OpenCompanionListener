# Release guide

Version **0.1.5** keeps the manually tested Windows EXE and bundled Companion TGZ. See [validation](VALIDATION-v0.1.5.md) and [smoke records](../SMOKE_TEST.md). Keep [v0.1.4](VALIDATION-v0.1.4.md), its tag, assets and history intact.

## Validate the source

1. Use the pins in [release-toolchain.json](../tools/release-toolchain.json) and the [developer instructions](DEVELOPMENT.md). Run Go race tests, both vet configurations, module tests, manifest validation, package regressions and the isolated dashboard checks. Check `git diff --check` and documentation links.
2. Record the owner's report separately from automated evidence. Keep test credentials private. Never stop a working listener or change a production profile for validation. Only run `node tools/smoke_listener.cjs <exe>` with dashboard port 17993 free and isolated test data.
3. Review the committed inventory for credentials, personal paths, settings, scripts, logs, caches and generated artifacts. Review any security scans against their own version, date and file hash.
4. Commit the reviewed source locally. The packager reads a clean `git archive HEAD`. It refuses an existing output directory. The source commit in the release build record is the intended tag target.

## Choose a packaging path

**For a new candidate** run `py -3.13 tools/package_release.py --output dist/candidate` from the repository root with the pinned tools on PATH. The normal builder uses the locked module toolchain and compiles the listener for Windows x64. Keep development dependencies for this build. Normalization preserves payload bytes and writes explicit directories before the files. Import and test the resulting TGZ on a separate Companion host or profile.

**For the approved v0.1.5 pair**, use the two retained test directories. The first contains the extracted tested EXE, tested TGZ and dashboard BUILD-INFO. The second contains the BUILD-INFO for the original module compilation. Confirm the trusted digests in [validation](VALIDATION-v0.1.5.md) first. Use PowerShell from the repository root.

```powershell
$pair = 'dist/test-v0.1.5-dashboard'
$moduleBuild = 'dist/test-v0.1.5-input-safety'
$inputs = @('--approved-builds', $pair, $moduleBuild)
py -3.13 tools/package_release.py --release --output dist/release-v0.1.5 @inputs
if ($LASTEXITCODE) { throw 'Packaging failed' }
py -3.13 tools/package_release.py --release --output dist/release-v0.1.5-reproduction @inputs
if ($LASTEXITCODE) { throw 'Repeat packaging failed' }
$dir = 'dist/release-v0.1.5'
if ((Get-Content "$dir/SHA256SUMS.txt" -Raw) -cne (Get-Content 'dist/release-v0.1.5-reproduction/SHA256SUMS.txt' -Raw)) {
    throw 'Package sets differ'
}
Get-Content "$dir/SHA256SUMS.txt" | ForEach-Object {
    $expected, $name = $_ -split '  ', 2
    if ((Get-FileHash -Algorithm SHA256 (Join-Path $dir $name)).Hash.ToLowerInvariant() -ne $expected) {
        throw "Checksum mismatch for $name"
    }
}
py -3.13 tools/validate_module_package.py "$dir/community-openlistener-0.1.5.tgz"
if ($LASTEXITCODE) { throw 'TGZ invalid' }
```

With `--approved-builds`, the packager compares the listener and module source inventories, toolchain, versions, build flags and input hashes with the original build records. Windows vet still runs. It skips both binary builds. `approvedBuilds` records the original commits and input metadata digests. `sourceCommit` identifies the full source snapshot packaged with the updated documentation. A byte change to the bundled HELP counts as a module source change. If an input differs, investigate before creating a new candidate and repeat the affected tests with owner review.

For a new Windows build with an unchanged module, the separate `--module-package` and `--module-sha256` options accept a verified TGZ. Do not combine them with `--approved-builds`. The `--release` flag only selects final local names and metadata. No packaging command publishes anything.

## Verify the five files

| Filename | Contents and checks |
| --- | --- |
| `OpenCompanionListener-v0.1.5-Windows-x64.zip` | Windows GUI EXE, full source, documentation, licenses and build record. Compare the extracted EXE to the approved file. |
| `community-openlistener-0.1.5.tgz` | Byte-identical to the tested TGZ. Check leading directory entries `pkg/` and `pkg/companion/`, then `pkg/companion/manifest.json`, bundled entrypoint, help and licenses. |
| `OpenCompanionListener-v0.1.5-Source.zip` | Committed files and build record. Check both ZIPs for safe paths, CRCs, inventory and exact source hashes. |
| `BUILD-INFO.json` | Version, packaged revision, artifact origins, toolchain, flags and hashes. Compare both embedded copies. |
| `SHA256SUMS.txt` | SHA-256 of the other four files. Verify independently. |

Repeatability here means both local packaging runs produced the same bytes from the same inputs. A clean-room source rebuild is a separate check.

## Publication and recovery

Obtain explicit owner approval for publication separately from preparation. Before publication, validate the planned release URLs in [GITHUB_RELEASE.txt](../GITHUB_RELEASE.txt) against the exact filenames and source tree. After authorization, use a new annotated `v0.1.5` tag on the verified source commit, the prepared Markdown and the five files above. Check remote CI, rendered links, anonymous downloads, hashes and a separate installation before recording those outcomes.

If a deployment fails, restore the previous EXE, module and matching private configuration backups. Correct a published defect in a new patch release. Never move a published tag or silently replace its binaries.
