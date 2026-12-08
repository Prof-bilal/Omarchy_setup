# Omarchy Setup Scanner & Auto-Config

Export an existing developer setup from Linux or Windows to a `cidata` volume. The project-built Omarchy 4.6.0 x86_64 ISO stages the export during installation and offers first-login setup. Windows inventory reports coverage for supported hardware, installed-app sources, developer runtimes, configuration settings, and WSL distribution reachability.

## Build and export

Go 1.26 or newer is required. From the repository root:

```sh
cd scanner
# Linux: install GTK 3 and WebKitGTK 4.1 development libraries first.
go test -tags desktop,production,webkit2_41 ./...
go build -o omarchy-scan ./cmd/omarchy-scan
GOOS=windows GOARCH=amd64 go build -o omarchy-scan.exe ./cmd/omarchy-scan
./omarchy-scan --out /path/to/cidata
```

On Windows, run `omarchy-scan.exe --out E:\` from PowerShell, with your volume letter. Omit `--out` to find a single mounted volume labeled `cidata`. Add `--include-vault` to include supported credentials and AI settings. Review the file list and confirm export, then enter a separate vault passphrase. For automation use `--non-interactive --yes` and `--passphrase-file` or `--passphrase-env` if including the vault.

The export creates `omarchy-setup/` next to the existing Gunner unattended-install files. Create `user_configuration.json` and `user_credentials.json` using the [Gunner autoinstall guide](https://github.com/omacom/omarchy-iso/blob/quattro/docs/autoinstall.md). Verify the install configuration selects the intended target disk. The migration handoff applies to installs that create the user during installation. Treat the whole volume as sensitive when the base installer configuration includes credentials.

### Desktop app (work in progress)

The separate Wails app is in `scanner/cmd/omarchy-desktop`. It scans locally, lets you choose detected applications and source-home-relative file paths with a native file picker, exports and verifies a portable bundle, and previews a Linux target restore. The bundle can be moved to the destination; restore execution is supported only when the app runs on that Linux target. Windows and macOS can scan/export but cannot execute Linux restore actions.

Build the frontend before running the app. On Linux install GTK 3 and WebKitGTK 4.1 development libraries first (`libgtk-3-dev` and `libwebkit2gtk-4.1-dev` on Ubuntu):

```sh
cd scanner/cmd/omarchy-desktop/frontend
npm ci && npm run build
cd ../../..
go run -tags desktop,production,webkit2_41 ./cmd/omarchy-desktop
```

On Windows and macOS, use the same frontend commands and run `go run -tags desktop,production ./cmd/omarchy-desktop` from `scanner/`. File selection starts empty and accepts selections from the source-home browser, native file/folder pickers, or one source-relative path per line. The browser omits symlinks and special files; the selection screen estimates payload size and shows entries omitted by export policy. App review uses the bundled catalog to show route sources and verification dates, while unknown apps remain visible. Sensitive content is a separate opt-in encrypted vault with passphrase confirmation; the backend collects only its existing allowlisted SSH, Git identity and supported AI configuration entries. On Linux targets, the summary offers a separate passphrase-protected import; it checks the payload digest and never overwrites existing files. Installable packages, full developer inventory review, durable compatibility decisions, and real-bridge UI end-to-end acceptance remain open.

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

The legacy destination is `<out>/omarchy-setup/` and must not already exist for a new export. Version 1 contains `setup_profile.json` and `style_profile.json`, with `app_plan.json`, `backgrounds/wallpaper.*`, and `vault.age` only when applicable. Existing output is never replaced. Success exits 0, declining export exits 2, and other errors exit 1.

### Portable manifest v1

Add `--bundle --files 'Documents/notes.txt,Projects/README.md'` to export a verified `migration-bundle/` alongside the legacy `omarchy-setup/`. Paths are relative to the scanned home directory. The scanner reports omitted files and writes opt-in vault entries separately as encrypted data. Use `omarchy-scan --inspect-bundle <out>/migration-bundle` to verify an exported bundle.

Selections can include directories. For example, `--files 'Documents,.config/omarchy,.config/hypr'` backs up regular files under those paths. Use `--files '.'` for visible home entries and add specific hidden settings directories to include them. Backup skips symlinks encountered during directory traversal, known credential paths, Git metadata, and caches. Review the selected paths for any other sensitive data before exporting. Single-boot preflight blocks an incomplete selection, such as inaccessible files or cloud placeholders, and checks again before copying.

To resume an interrupted bundle export, repeat the original command and add `--resume-export .migration-bundle-<id>` using the pending directory name from the error or the output directory. Keep the same output directory, selected paths, and export choices. Resume verifies staged blobs against the current source, recopies missing blobs, and rejects a corrupt staged blob. The portable format is documented in [`MIGRATION_SCHEMA.md`](MIGRATION_SCHEMA.md).

The single-boot export records native and foreign pacman packages, Flatpak apps, and supported mise inventory in the verified bundle. It requires `--include-vault` and a separate passphrase because the encrypted payload contains only the allowlisted source `/etc/hostname`, `/etc/locale.conf`, and `/etc/vconsole.conf` files for manual recovery; those files are never written automatically to target `/etc`. First-login restore previews native package actions and verified Flathub candidates for approval. Foreign pacman packages and non-Flathub apps are listed for manual installation. Custom mise backends are omitted. The full single-boot workflow still requires validation in a disposable VM.

On macOS, the scanner checks for writable volumes labeled CIDATA under `/Volumes`. Use `--out` when multiple CIDATA volumes are mounted. Portable inventory includes Homebrew apps, application bundle IDs, optional Mac App Store IDs if `mas` is installed, and the macOS version. Wallpaper and terminal appearance support is best-effort. These probes read local settings without requesting Keychain access.

## Review Windows apps

Review detected apps before exporting. Confirm the same apps in a batch, then choose alternatives or manual routes for the remaining apps. Mark unresolved apps that are essential to your work. The scanner distinguishes a known compatibility gap from an app it cannot identify. On Windows it reads registered desktop apps, current-user Store apps, and installed Scoop app directories locally; source failures are reported as partial or unavailable coverage. It does not query WinGet sources. For additional WinGet identity matches, pass an existing `winget export` JSON file with `--winget-export <file>`. WinGet may contact sources when generating that file separately. Hardware probes cover GPU vendor, Secure Boot state and a controller-name heuristic; they are not a hardware compatibility guarantee. Developer inventory covers supported Node.js, Python, Go and Rust runtime commands plus `.mise.toml` and `.tool-versions` declarations. WSL homes are scanned only when the distribution is reachable and exposes a `/home/...` path; inaccessible distributions are reported separately.

The export records app choices and follow-up names in `app_plan.json`. In a noninteractive export, Windows app decisions are deferred. First login offers the selected official Arch and verified Flathub apps for install. Vendor downloads, web apps, and preserving Windows are manual choices. Copying applications, documents, and app settings is a separate step.

Before changing a UEFI installation, save the boot-entry snapshot with `sudo efibootmgr -v > efibootmgr-before.txt` and keep it with the migration bundle notes. If a firmware entry disappears after installation, inspect the new layout with `sudo efibootmgr -v`, then recreate the intended entry only after confirming the disk and EFI loader path, for example: `sudo efibootmgr --create --disk /dev/nvme0n1 --part 1 --label Omarchy --loader '\EFI\Linux\limine.conf'`. The disk and partition numbers are machine-specific; do not copy this command unchanged. Keep Windows recovery media and its BitLocker recovery key available before partition changes.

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

## Preview and restore a portable bundle

The Ubuntu package policy targets [Ubuntu 24.04 LTS](https://documentation.ubuntu.com/release-notes/24.04/) and the Fedora policy targets [Fedora 44](https://discussion.fedoraproject.org/t/fedora-linux-43-has-reached-end-of-life/210034). The package-and-file smoke test passed in an Ubuntu 24.04 cloud VM. Run the same test on either target with a verified amd64 cloud image and x86-64 UEFI firmware:

```sh
bash omarchy-integration/test-target-vm.sh ubuntu /path/to/ubuntu-cloud.img /path/to/OVMF.fd
```

Use `fedora` and a Fedora 44 cloud image for Fedora. The harness runs QEMU with a temporary disk overlay and logs the guest result. It requires network access inside the VM to refresh package metadata and requires `fd-find` to be absent from the base image.

```sh
omarchy-auto-setup restore-bundle --target ubuntu --dry-run /path/to/migration-bundle
omarchy-auto-setup restore-bundle --target ubuntu --skip-packages --yes /path/to/migration-bundle
```

Substitute `fedora` for a Fedora target. Preview lists actions, package privilege requirements, and items that need manual follow-up. Execution requires `--yes` and checks the installed distro and release again. Native APT or DNF installs require an administrator and use the configured repositories. Flatpak uses the existing per-user Flathub remote. Package tools report network and transaction failures when run. Files use the current home by default, preserve existing files unless `--overwrite` is set, and are verified against their bundle hashes. The adapters do not automatically restore settings, repositories, or the encrypted archive.

Retry with the same bundle, destination account and home, options, and state path. The state records the destination identity and is locked during restore. A previously copied file with identical content can be recorded as complete on retry. Conflicting contents still require review. State from earlier builds that omitted destination identity cannot be resumed automatically. Use `--state <new-path>` after reviewing the existing destination.
