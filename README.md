# Omarchy Setup Scanner & Auto-Config

Export an existing developer setup from Linux or Windows to a `cidata` volume. The project-built Omarchy 4.6.0 x86_64 ISO stages the export during installation and offers first-login setup. Windows inventory reports coverage for supported hardware, installed-app sources, developer runtimes, configuration settings, and WSL distribution reachability.

## Build and export

Go 1.25 or newer is required. From the repository root:

```sh
cd scanner
go test ./...
go build -o omarchy-scan ./cmd/omarchy-scan
GOOS=windows GOARCH=amd64 go build -o omarchy-scan.exe ./cmd/omarchy-scan
./omarchy-scan --out /path/to/cidata
```

On Windows, run `omarchy-scan.exe --out E:\` from PowerShell, with your volume letter. Omit `--out` to find a single mounted volume labeled `cidata`. Add `--include-vault` to include supported credentials and AI settings. Review the file list and confirm export, then enter a separate vault passphrase. For automation use `--non-interactive --yes` and `--passphrase-file` or `--passphrase-env` if including the vault.

The export creates `omarchy-setup/` next to the existing Gunner unattended-install files. Create `user_configuration.json` and `user_credentials.json` using the [Gunner autoinstall guide](https://github.com/omacom/omarchy-iso/blob/quattro/docs/autoinstall.md). Verify the install configuration selects the intended target disk. The migration handoff applies to installs that create the user during installation. Treat the whole volume as sensitive when the base installer configuration includes credentials.

### CLI compatibility contract

`omarchy-scan` keeps these flags and the version-1 bundle layout during the universal-toolkit transition:

| Flag | Current behavior |
|---|---|
| `--out <path>` | Use an existing output directory or mounted `cidata` volume. Without it, export requires exactly one detectable `cidata` volume. |
| `--non-interactive` | Disable prompts; must be combined with `--yes`. Windows app choices are deferred. |
| `--yes` | Approve export without the final confirmation prompt; Windows app choices are deferred. |
| `--include-vault` | Include supported SSH, portable Git and AI config entries when found. |
| `--passphrase-file <path>` | Read the vault passphrase from a file; only valid with `--include-vault`. |
| `--passphrase-env <name>` | Read the vault passphrase from the named environment variable; mutually exclusive with `--passphrase-file`. |
| `--bar top\|bottom` | Override the detected bar position. |
| `--winget-export <path>` | On Windows, read an existing WinGet export JSON; the scanner does not generate it. |

The destination is `<out>/omarchy-setup/` and must not already exist. Version 1 contains `setup_profile.json` and `style_profile.json`, with `app_plan.json`, `backgrounds/wallpaper.*`, and `vault.age` only when applicable. Existing output is never replaced. Success exits 0, export cancellation exits 2, and other errors exit 1. These are compatibility expectations; a future universal bundle will use a distinct format and explicit migration path.

### Portable manifest v1

The repository now defines a separate universal manifest contract in [`MIGRATION_SCHEMA.md`](MIGRATION_SCHEMA.md), [`schemas/migration-manifest-v1.schema.json`](schemas/migration-manifest-v1.schema.json), and `scanner/internal/manifest`. The current CLI continues to read and write the legacy `omarchy-setup/` format; it does not yet export universal bundles. The new package provides bounded parsing, validation, canonical SHA-256 metadata, and a deliberately lossy legacy conversion. File payload collection and byte-level verification remain a later backup-engine phase.

## Review Windows apps

Review detected apps before exporting. Confirm the same apps in a batch, then choose alternatives or manual routes for the remaining apps. Mark unresolved apps that are essential to your work. The scanner distinguishes a known compatibility gap from an app it cannot identify. On Windows it reads registered desktop apps, current-user Store apps, and installed Scoop app directories locally; source failures are reported as partial or unavailable coverage. It does not query WinGet sources. For additional WinGet identity matches, pass an existing `winget export` JSON file with `--winget-export <file>`. WinGet may contact sources when generating that file separately. Hardware probes cover GPU vendor, Secure Boot state and a controller-name heuristic; they are not a hardware compatibility guarantee. Developer inventory covers supported Node.js, Python, Go and Rust runtime commands plus `.mise.toml` and `.tool-versions` declarations. WSL homes are scanned only when the distribution is reachable and exposes a `/home/...` path; inaccessible distributions are reported separately.

The export records app choices and follow-up names in `app_plan.json`. In a noninteractive export, Windows app decisions are deferred. First login offers the selected official Arch and verified Flathub apps for install. Vendor downloads, web apps, and preserving Windows are manual choices. Copying applications, documents, and app settings is a separate step.

## Prepare the project ISO

Run the build on a disposable x86_64 host with Go, Git, and Docker access. Gunner’s builder uses a privileged container. The pinned Gunner checkout provides the digest-qualified Arch build image.

```sh
git clone https://github.com/omacom/omarchy-iso.git ../omarchy-setup-gunner
git -C ../omarchy-setup-gunner switch --detach 6d67228f4763faa7cd985f4a091f4268d650f812
./omarchy-integration/build-iso.sh --build ../omarchy-setup-gunner
```

The build checks that the root image contains Omarchy 4.6.0. The custom ISO uses Gunner’s standard build path. Secure Boot requires a compatible signing and enrollment path for the custom artifact. If the stable mirror advances, the build needs a mirror snapshot with the compatible packages. Use `--prepare` on a fresh pinned checkout to build the runner and apply the patch without launching Docker. The resulting ISO and SHA-256 file are written to the Gunner checkout’s `release/` directory. For a VM-free handoff check after preparing the checkout, run `./omarchy-integration/test-cidata.sh ../omarchy-setup-gunner`.

## First login and recovery

The first login applies offline appearance settings and opens a terminal for the remaining steps. SSH keys and AI settings are optional. Existing files are preserved, and imports with conflicts are recorded for manual resolution. Review imported AI settings before activation. HTTPS Git repositories are reported for manual cloning.

```sh
omarchy-auto-setup status
omarchy-auto-setup retry
omarchy-auto-setup rollback-theme
```

If mapped packages are missing, the wizard asks before refreshing Arch package databases with a full system upgrade. Verified Flathub installs use a dedicated per-user remote. A selected app that leaves the verified subset is shown for follow-up.

Setup state and logs live in `~/.local/state/omarchy-setup/`. Rollback restores the saved theme, shell settings, monitor rules and terminal configuration. A later login does not reapply the rolled-back appearance.

The desktop detectors read supported local configuration and use defaults when settings are unavailable. Imported runtimes are installed at the detected versions. Source tools without official Arch package mappings require manual installation.
