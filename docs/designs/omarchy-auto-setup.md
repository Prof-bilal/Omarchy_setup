# Omarchy Setup Scanner & Auto-Config (v1)

*   **Author:** Prof-bilal
*   **Status:** Proposed
*   **Date:** 2026-12-03

--------------------------------------------------------------------------------

## Implementation baseline

The project targets **Omarchy 4.6.0 x86_64** with a pinned Gunner build. Gunner reuses its read-only `cidata` mount to validate and stage the optional export, then delivers it to the installer-selected user after provisioning. Omarchy's `post-boot.d` hook starts the Go runner. Appearance updates use the Omarchy shell, `omarchy-theme-set`, and Lua-based monitor configuration. Package installation uses the existing databases or a user-approved full system upgrade. These decisions supersede the legacy installer, Waybar, and partial-upgrade commands described in the proposal below.

The Windows scanner reviews locally detected apps against a versioned compatibility catalog. The optional `app_plan.json` records decisions. First login can install approved official Arch or verified Flathub apps and records manual follow-up for remaining apps. Existing bundles retain their original profile contract.

The scanner and runner share Go 1.25 validation. The scanner supports an explicit `--include-vault` flag. See the [repository README](../../README.md) for the current build, setup, and recovery commands.

## Overview

Omarchy Setup Scanner & Auto-Config (v1) enables developers migrating from Windows (including WSL2) or other Linux distributions to move their working environment to **Omarchy** (an Arch Linux + Hyprland developer environment) without manually reconfiguring themes, development runtimes, AI coding agents, and Git repositories.

The design separates OS-agnostic scanning from Omarchy-side resolution: a static Go pre-install scanner (`omarchy-scan`) captures setup intent into a versioned `cidata` (cloud-init NoCloud FAT32 volume) bundle and seals portable credentials plus allowlisted AI configs into a single passphrase-encrypted `age` vault (`vault.age`). During installation, `archinstall` only copies the optional bundle into the target user's state directory and registers a first-login Hyprland autostart hook, avoiding network or package-install steps inside `archinstall`. At first login, `omarchy-auto-setup` applies the generated theme and display scaling offline (Phase A), then launches an interactive terminal wizard (Phase B) to connect Wi-Fi if needed, unlock `vault.age`, install official Arch packages and `mise` (a runtime version manager) toolchains, and clone SSH Git repositories with checkpointed retry and pre-migration theme rollback.

## The Problem

1. **High Migration Cost**: Switching from Windows or another Linux distro to Omarchy currently requires manually reinstalling language runtimes and tools, cloning repositories, reconfiguring AI agents (`~/.claude.json`, `~/.claude/settings.json`, `~/.cursor/mcp.json`, `~/.vibe/config.toml` for Mistral Vibe CLI), and recreating visual preferences.
2. **Existing `cidata` Limitations**: Omarchy's current unattended `cidata` mechanism only handles base system settings (`user_configuration.json`, `user_credentials.json`, `authorized_keys`, `tailscale_authkey`). It does not carry user-space tools, visual styling, AI configurations, or Git projects.
3. **Real-World Migration Failure Modes**:
    *   **Pre-Boot Firmware Traps**: Windows users can encounter ISO boot and installer hangs caused by Secure Boot being enabled or storage controllers set to RAID/RST instead of AHCI.
    *   **Broken Configs & Theme Menus**: Copying raw `~` or `.config` files across OSes breaks Omarchy's theme menus, Ghostty tab themes, and Chromium extension manifests, and conflicts with Omarchy's Hyprland/Waybar defaults.
    *   **Installer Hangs & Secret Exposure**: Running heavy package installs or `git clone` inside `archinstall` risks stalling the installer, while storing plaintext SSH keys or API tokens on a FAT32 `cidata` drive exposes credentials.

## Goals

*   Capture visual preferences (wallpaper asset, light/dark mode, terminal color palette/font, bar placement) from Windows and Linux and generate a compatible Omarchy theme from `/usr/share/omarchy/themes/` templates (`colors.toml` palette file, `light.mode` flag file, `backgrounds/`), applied via `omarchy-theme-set` (Omarchy's theme switcher CLI).
*   Capture supported development runtimes (for `mise`), mapped desktop/CLI apps (mapped to official Arch `pacman` packages), Git repository remotes, and an explicit allowlist of AI agent configs (`~/.claude.json`, `~/.claude/settings.json`, `~/.cursor/mcp.json`, `~/.vibe/config.toml`).
*   Run pre-flight firmware and repository checks (Secure Boot, AHCI vs. RAID, GPU vendor, display DPI/scaling, dirty/local-only git repos, HTTPS Credential Manager auth) and present a plain-English summary before sealing the bundle.
*   Keep all sensitive files (SSH keys, `.gitconfig`, and allowlisted AI agent config files) out of plaintext `cidata` JSON by sealing them inside a single `age -p` encrypted tarball (`vault.age`).
*   Deliver the bundle to a local directory or an existing `cidata`-labeled FAT32 USB partition without modifying or flashing raw ISO block devices.
*   Execute first-login hydration idempotently in user space (`~/.local/state/omarchy-setup/`) with persistent logging, non-fatal per-package/per-repo handling, single-command retry (`omarchy-auto-setup retry`), and pre-migration theme rollback (`omarchy-auto-setup rollback-theme`).

## Non-Goals

*   **macOS support in v1**: Deferred to v2 to avoid Gatekeeper/TCC Full Disk Access, binary plist, `.heic` wallpaper, and Keychain complexity in v1.
*   **Raw USB ISO flashing & hybrid partition editing**: Users flash the Omarchy ISO with existing tools (Rufus, Balena Etcher, Ventoy, `dd`); `omarchy-scan` writes only the `/omarchy-setup/` bundle to a `cidata` drive or directory.
*   **Cross-OS Wi-Fi profile conversion**: Rather than converting Windows/Linux Wi-Fi XML/keyfiles into `NetworkManager`/`iwd` profiles, the first-login wizard prompts for Wi-Fi interactively if offline.
*   **Browser profiles and OS-locked sessions**: Browser extensions, cookies, and Windows DPAPI-protected app sessions cannot transfer across OSes and are excluded.
*   **Raw dotfile archives and custom install scripts**: Arbitrary `dotfiles.tar.gz` and `setup_script.sh` execution are excluded because they break Omarchy's default setup.
*   **Global package dumps and unattended AUR builds**: `npm list -g`, `pip freeze`, `gem list`, and automated AUR compilation are excluded from v1.

## Critical User Journeys (CUJs)

### CUJ 1: Pre-Install Scan & Bundle Creation (Windows or Linux)

*   **Given**: A user on Windows (native or WSL2) or Linux wants to migrate to Omarchy and has a target directory or `cidata`-labeled FAT32 USB drive.
*   **When**: The user runs `omarchy-scan`, reviews the pre-flight report (firmware/BIOS readiness, mapped vs. skipped apps, visual approximations, dirty/HTTPS-only git repos, and exact files entering `vault.age`), confirms inclusion, and enters one vault passphrase.
*   **Then**: The scanner writes `setup_profile.json`, `style_profile.json`, the copied wallpaper under `backgrounds/`, and `vault.age` to `<target>/omarchy-setup/` without modifying any files on the source OS. (If written to a local directory, the user copies `omarchy-setup/` onto a `cidata` USB before booting the Omarchy ISO.)

### CUJ 2: Unattended Install & First-Login Hydration (Omarchy)

*   **Given**: The user boots the target machine from the Omarchy ISO with the `cidata` volume attached and completes unattended `archinstall`.
*   **When**: The system reboots and the user logs into Omarchy for the first time.
*   **Then**: `omarchy-auto-setup phase-a` runs headlessly to apply the generated theme (`omarchy-theme-set`), Waybar preset, and display scaling offline. Next, Hyprland opens `xdg-terminal-exec` running `omarchy-auto-setup phase-b` to connect Wi-Fi if offline, prompt once for the `vault.age` passphrase, install mapped `pacman` packages (via `sudo`) and `mise` runtimes non-fatally, extract AI configs/SSH keys, and clone SSH Git repositories while logging to `~/.local/state/omarchy-setup/setup.log`.

### CUJ 3: Partial Failure Recovery & Theme Rollback

*   **Given**: A network drop, wrong vault passphrase, or unreadable generated theme occurs during first-login hydration.
*   **When**: The user skips or cancels the passphrase prompt, a package/repo fails, or the user runs the recovery/rollback command.
*   **Then**: The desktop remains usable, failed items are recorded in `~/.local/state/omarchy-setup/state.json` for idempotent retry via `omarchy-auto-setup retry`, and `omarchy-auto-setup rollback-theme` restores the pre-migration Omarchy theme, `monitors.conf`, and Waybar config in one command.

--------------------------------------------------------------------------------

## Technical Plan (Architecture)

The system uses a **two-stage architecture** separated by a versioned JSON contract (`setup_profile.json` and `style_profile.json`). Source-OS scanners emit OS-agnostic profiles; an Omarchy-side resolver translates those profiles into native Arch/Omarchy configuration.

```mermaid
flowchart LR
    subgraph SourceOS["Source Machine (Windows + WSL2 / Linux)"]
        Scan["omarchy-scan (Go CLI)"] --> Preflight["Pre-Flight Checks<br/>(Secure Boot, AHCI, Dirty Repos, Auth)"]
        Preflight --> SecretExt["Vault Packer<br/>(SSH, Git, Allowlisted AI Configs)"]
        Scan --> IR["setup_profile.json<br/>style_profile.json<br/>backgrounds/"]
        SecretExt --> Vault["vault.age<br/>(age -p .tar.gz)"]
    end

    subgraph Media["cidata Volume / Directory"]
        IR --> Bundle["cidata:/omarchy-setup/"]
        Vault --> Bundle
    end

    subgraph TargetOS["Target Machine (Omarchy)"]
        Bundle --> Archinstall["archinstall Hook<br/>(Copy to ~/.local/state/omarchy-setup/)"]
        Archinstall --> Offline["Phase A: Headless Offline Setup<br/>(omarchy-theme-set, Waybar, monitors.conf)"]
        Offline --> Online["Phase B: Terminal Wizard<br/>(Wi-Fi -> age unlock -> sudo pacman + mise -> git clone)"]
    end
```

### 1. Pre-Install Scanner (`omarchy-scan`, Go 1.23 Static Binary)

*   **Supported v1 Source Adapters**:
    *   *Windows + WSL2*: Reads wallpaper/DPI from Registry (`HKCU\Control Panel\Desktop`), terminal palette/font from Windows Terminal `settings.json`, app IDs from Winget/Scoop, runtime versions from `.tool-versions`/`.mise.toml` or CLI probes (`node -v`, `python3 --version`, `go version`, `rustc --version`), and scans `~/Projects/` or `~/code/`. Enumerates WSL2 distros (`wsl.exe -l -q`) to collect Linux-side repos, SSH keys, and AI configs (WSL2 takes precedence on SSH/AI collisions; repos are deduplicated by `remote_url`). Prompts interactively for `bar_position` (`top` vs. `bottom`, defaulting to `top`).
    *   *Linux*: Reads wallpaper, light/dark mode, font, and panel position from GNOME (`gsettings`), KDE (`kdeglobals`), or Hyprland/Sway configs; terminal palettes from Alacritty, Kitty, or Ghostty; explicit app lists from `pacman`, `apt`, `dnf`, or `flatpak`; and runtime versions from `mise`/`.tool-versions` or CLI probes.
*   **Pre-Flight Auditor**: Queries Secure Boot, storage controller mode (AHCI vs. RAID/RST), GPU vendor, display DPI/scaling, target `cidata` free space, dirty/local-only Git repos, and HTTPS Credential Manager remotes. Prints a plain-English summary before sealing `vault.age`.
*   **Vault Packer**: Packs `~/.ssh/*`, portable keys from `~/.gitconfig` (stripping Windows-only `credential.helper = manager`, `core.autocrlf = true`, and `C:\...` `gpg.program` paths), and the explicit AI config allowlist (`~/.claude.json`, `~/.claude/settings.json`, `~/.cursor/mcp.json`, `~/.vibe/config.toml`, skipping absent files) into a `.tar.gz` encrypted with `filippo.io/age` passphrase mode (`vault.age`).

### 2. `cidata` Bundle Contract

All files live under `<cidata>/omarchy-setup/` and are optional so existing `cidata` unattended installs behave identically when absent.

*   **`setup_profile.json`** (`schema_version: 1`): Hardware metadata (`gpu_vendor`, `display_scale`), `canonical_apps` list, `runtimes` map (`mise` keys/versions), `git_repos` list (`remote_url`, `target_rel_path` relative to `$HOME`, `branch`, `auth_type`), and non-secret `ai_configs` metadata (`tool`, `rel_path`) for pre-flight display.
*   **`style_profile.json`** (`schema_version: 1`): `mode` (`dark | light`), `wallpaper_file` (`backgrounds/<name>`), `font_family`, `font_size`, `bar_position` (`top | bottom`), and optional `palette` (`bg`, `fg`, `accent`, `color0..color15`).
*   **`vault.age`**: `age -p` encrypted `.tar.gz` containing `ssh/`, `gitconfig`, and `ai_configs/`.

### 3. Modified Omarchy `cidata` & First-Login Runner

*   **`archinstall` Hook**: Copies `cidata:/omarchy-setup/` to `/home/<user>/.local/state/omarchy-setup/` (`0700` dir, `0600` on `vault.age`, owned by `<user>:<user>`), writes `~/.config/hypr/autostart-omarchy-setup.conf`, and appends `source = ~/.config/hypr/autostart-omarchy-setup.conf` to `~/.config/hypr/hyprland.conf`.
*   **Phase A — Headless Offline Setup (`omarchy-auto-setup phase-a`)**:
    *   Snapshots active theme name from `~/.config/omarchy/current/theme.name` to `~/.local/state/omarchy-setup/rollback_theme`, and backs up `~/.config/hypr/monitors.conf` and `~/.config/waybar/config.jsonc` into `~/.local/state/omarchy-setup/backup/`.
    *   Generates `~/.config/omarchy/themes/migrated/` from `/usr/share/omarchy/themes/tokyo-night/` templates using `style_profile.json` and base-ISO fonts (falling back to the active Omarchy theme if no palette was captured), runs `omarchy-theme-set "migrated"`, updates `position` in `~/.config/waybar/config.jsonc` (`pkill -SIGUSR2 waybar || true`), and writes `monitor=,preferred,auto,<scale>` to `~/.config/hypr/monitors.conf` if `display_scale > 1`.
*   **Phase B — Interactive Terminal Wizard (`xdg-terminal-exec omarchy-auto-setup phase-b`)**:
    1.  Checks `network-online.target`; if offline, prompts the user to connect Wi-Fi interactively via `nmcli`/`iwctl`.
    2.  Prompts once for the `vault.age` passphrase (with retry and "skip for now" so desktop access is not blocked if the user skips or cancels), safely extracts `ssh/` (`0700` dir, `0600` keys; rejecting `..`/symlinks), `gitconfig`, and `ai_configs/`. Starts `ssh-agent` if SSH keys are passphrase-protected.
    3.  Syncs package DB (`sudo pacman -Sy`), filters `canonical_apps` against `pacman -Si` (marking missing packages in `state.json`), and runs `sudo pacman --noconfirm --needed -S` on valid packages plus `mise install` for runtimes (and mapped `fonts.json` packages if present).
    4.  Clones `auth_type == "ssh"` repos into `$HOME/<target_rel_path>` (skipping/logging `https` repos), records checkpoints in `~/.local/state/omarchy-setup/state.json` and logs in `~/.local/state/omarchy-setup/setup.log`, and removes the Hyprland autostart drop-in once the pass completes.

--------------------------------------------------------------------------------

## Alternatives Considered

### Alternative A: Include macOS Support in v1

*   **Pros**: Covers all three major desktop platforms at launch.
*   **Cons**: Requires handling macOS TCC/Full Disk Access permissions, parsing binary property lists and Keychain secrets, and converting `.heic`/dynamic wallpapers, which increases scanner surface area and testing scope.
*   **Reason for Rejection**: macOS platform friction adds high engineering cost and fragility for v1; deferred to v2 so v1 can focus on Windows (including WSL2) and Linux.

### Alternative B: Custom Raw USB ISO Flasher & Hybrid Partitioner

*   **Pros**: Combines ISO flashing and `cidata` writing into a single CLI step.
*   **Cons**: Writing raw block devices and editing GPT/ISO9660 headers on Windows and Linux carries high risk of disk-wipe bugs and boot-sector corruption.
*   **Reason for Rejection**: Users already flash ISOs with Rufus, Balena Etcher, Ventoy, or `dd`; having `omarchy-scan` write only to a `cidata` volume or directory avoids implementing raw disk-writing and partition-editing logic in v1.

### Alternative C: Raw Cross-OS Dotfile & Session Copying (`dotfiles.tar.gz` + `setup_script.sh`)

*   **Pros**: Captures every user file verbatim without needing an intermediate schema.
*   **Cons**: OS-locked sessions (Windows DPAPI) cannot decrypt on Linux, and restoring raw `~`/`.config` files overwrites Omarchy defaults—breaking theme menus, Ghostty tab themes, and Chromium extension manifests.
*   **Reason for Rejection**: Verbatim dotfile/session restores break Omarchy's default Hyprland/Waybar setup and fail across OS security boundaries.

### Alternative D: Regex Secret Stripping with `vault://` Placeholders

*   **Pros**: Keeps AI config templates readable in plaintext `setup_profile.json`.
*   **Cons**: Any unrecognized token format leaks in plaintext to FAT32 `cidata`, and requires a custom template-substitution engine on the target machine.
*   **Reason for Rejection**: Sealing the allowlisted AI config files directly inside `vault.age` prevents plaintext AI config secrets from being written to `cidata` and removes the templating engine.

### Alternative E: Skip All Secrets & Credentials in v1

*   **Pros**: Eliminates cryptography, passphrase prompts, and secret-hygiene risk on `cidata`.
*   **Cons**: Unattended cloning of private Git repositories fails on first boot.
*   **Reason for Rejection**: Skipping SSH keys and git credentials leaves private Git repository cloning broken on first boot.

### Alternative F: Encrypt Secrets with Target LUKS Password or Custom Crypto

*   **Pros**: Avoids a separate vault passphrase or external crypto dependency.
*   **Cons**: Target LUKS passphrases may not exist during pre-install scanning, and custom crypto introduces key-derivation bugs.
*   **Reason for Rejection**: Standard `age -p` encryption is cross-platform and independent of target disk state.

--------------------------------------------------------------------------------

## Non-Functional Requirements

*   **Security & Privacy**: No plaintext secrets or AI config payloads are written to FAT32 `cidata`. `vault.age` uses standard `age -p` passphrase encryption. Decrypted secrets exist only in user home (`0700` `~/.ssh/`, `0600` private keys) after first-login unlock, tar extraction rejects path traversal (`..`) and unexpected symlinks, and the wizard prompts the user to eject/wipe the `cidata` USB after import.
*   **Performance & Latency**: `archinstall` adds only a local file copy and Hyprland autostart drop-in, deferring all package installation and repository cloning to first login. Phase A offline theme and scaling target under 5 seconds at first login.
*   **Rollout & Rollback**: All `cidata:/omarchy-setup/` files are optional and versioned (`schema_version: 1`). Every Phase B step is checkpointed in `state.json`; `omarchy-auto-setup retry` resumes failed/skipped steps, and `omarchy-auto-setup rollback-theme` restores the pre-migration Omarchy theme, `monitors.conf`, and `waybar/config.jsonc`.

## Risks & Mitigations

*   **Package Mapping Drift**: Upstream Arch `pacman` package names or source-OS Winget/APT IDs can change over time. *Mitigation*: Keep mappings in versioned JSON tables (`source_apps.json`, `apps.json`), pre-validate via `pacman -Si` before installing, and log missing packages non-fatally.
*   **Passphrase Loss or Skip**: If the user forgets their `vault.age` passphrase, SSH keys and AI configs cannot be recovered from the vault. *Mitigation*: Desktop login and package/theme setup still succeed; `omarchy-auto-setup retry` allows re-attempting unlock later.
*   **Large Repositories & Disk Space**: Cloning large monorepos or Git LFS repos can exhaust target disk space or bandwidth. *Mitigation*: Pre-flight summary lists all detected remotes and lets the user deselect repos before sealing the bundle; Phase B clones with an optional `--depth=1` flag and logs failures non-fatally.
*   **Display & Connector Mismatches**: Migrating between displays with different resolutions or DPI can make scaling unreadable. *Mitigation*: Write generic `monitor=,preferred,auto,<scale>` in `~/.config/hypr/monitors.conf`, back up prior configs, and restore them via `omarchy-auto-setup rollback-theme`.

--------------------------------------------------------------------------------

## Detailed Implementation Plan

Organize the implementation into 5 phases across `./schemas/`, `./scanner/`, `./omarchy-integration/`, and top-level documentation. Each phase leaves the repository in a buildable, testable state.

### Phase 1: Contracts, Schemas & Shared IR Types

1.  **`./schemas/setup_profile.schema.json` (Create)**: Define JSON Schema (`$schema: https://json-schema.org/draft/2020-12/schema`, `additionalProperties: false`, `schema_version: 1`; required: `schema_version`, `source_os` enum `["windows","linux"]`, `hardware` `{gpu_vendor: enum["nvidia","amd","intel","unknown"], display_scale: number}`, `canonical_apps: string[]`, `runtimes: object<string,string>`, `git_repos: {remote_url: string, target_rel_path: string, branch: string, auth_type: enum["ssh","https","local"]}[]`, `ai_configs: {tool: enum["claude","cursor","vibe"], rel_path: string}[]`).
2.  **`./schemas/style_profile.schema.json` (Create)**: Define JSON Schema (`$schema: https://json-schema.org/draft/2020-12/schema`, `additionalProperties: false`, `schema_version: 1`; required: `schema_version`, `mode` enum `["dark","light"]`, `bar_position` enum `["top","bottom"]`; optional: `wallpaper_file: string`, `font_family: string`, `font_size: number`, `palette: {bg, fg, accent, color0..color15}` with all 19 hex keys required when `palette` is present).
3.  **`./scanner/go.mod`, `./scanner/go.sum`, `./scanner/internal/ir/types.go`, `./scanner/internal/ir/types_test.go` (Create)**: Pin module `github.com/prof-bilal/omarchy-setup/scanner`, Go `1.23`, `filippo.io/age v1.2.0`, `golang.org/x/sys`; implement Go structs with `Validate()` and unit tests for valid/invalid schemas, enums, and missing fields.
    *   *Phase 1 Gate*: `cd scanner && go test ./internal/ir/...`

### Phase 2: Pre-Flight Auditor, OS Adapters & `vault.age` Packer

4.  **`./scanner/internal/preflight/preflight.go`, `preflight_windows.go`, `preflight_linux.go` (Create)**: Use `//go:build windows` and `//go:build linux`; query Secure Boot (`Confirm-SecureBootUEFI` / `/sys/firmware/efi/efivars/SecureBoot-*`), storage controller (`Get-PnpDevice` / `lspci`), GPU vendor, DPI scale, target `cidata` free space, and scan `~/Projects`, `~/code`, `~/work` (depth <= 3) for dirty/unpushed repos and HTTPS credential helpers.
5.  **`./scanner/mappings/source_apps.json` (Create)**: Embed via `//go:embed mappings/source_apps.json`; schema `{ "schema_version": 1, "mappings": { "<source_id>": "<canonical_id>" } }` covering `neovim`, `git`, `ripgrep`, `fd`, `fzf`, `tmux`, `docker`, `gh`, `jq`, `lazygit`, `btop`, `vscode`, `cursor`.
6.  **`./scanner/internal/adapters/windows.go`, `wsl.go`, `linux.go` (Create)**:
    *   *Windows + WSL2* (`//go:build windows`): Read `HKCU\Control Panel\Desktop` (`WallPaper`, `LogPixels`) and `Themes\Personalize\AppsUseLightTheme`, strip JSONC comments from Windows Terminal `settings.json` (Store + Unpackaged paths), parse `winget list` / `scoop export`, probe `.tool-versions`/`.mise.toml` + `node -v`/`python3 --version`/`go version`/`rustc --version`, decode `wsl.exe -l -q` (UTF-16LE), and merge `\\wsl$\<distro>\home\<user>` (WSL2 takes precedence on SSH/AI collisions; repos deduplicated by `remote_url`).
    *   *Linux* (`//go:build linux`): Read GNOME (`gsettings`), KDE (`kdeglobals`), Hyprland/Sway configs, Alacritty/Kitty/Ghostty palettes, `pacman`/`apt`/`dnf`/`flatpak` explicit packages, and `.tool-versions`/`.mise.toml` + runtime CLI probes.
7.  **`./scanner/internal/secrets/vault.go` (Create)**: Pack `~/.ssh/*`, portable keys from `~/.gitconfig` (excluding Windows-only `credential.helper = manager`, `core.autocrlf = true`, `C:\...` `gpg.program`), and allowlisted AI configs (`~/.claude.json`, `~/.claude/settings.json`, `~/.cursor/mcp.json`, `~/.vibe/config.toml`, skip-if-absent) into an in-memory `.tar.gz` (`ssh/`, `gitconfig`, `ai_configs/<tool>/...`) encrypted with `filippo.io/age` scrypt passphrase mode (`vault.age`).
8.  **`./scanner/internal/bundle/writer.go` & `./scanner/cmd/omarchy-scan/main.go` (Create)**: Support `--out <dir-or-cidata-mount>` (auto-detects `cidata` mount if omitted), `--non-interactive`, `--passphrase-env <VAR>`, `--passphrase-file <path>`, `--yes` (exit codes: `0` ok, `1` error, `2` user aborted). Write `setup_profile.json`, `style_profile.json`, `backgrounds/<wallpaper>`, and `vault.age` into `<out>/omarchy-setup/`.
    *   *Phase 2 Gate*: `cd scanner && go build ./cmd/omarchy-scan && go test ./internal/...`

### Phase 3: Omarchy Target Integration & First-Login Runner

9.  **`./omarchy-integration/mappings/apps.json` & `./omarchy-integration/mappings/fonts.json` (Create)**: Install to `/usr/share/omarchy-setup/mappings/` (overrideable via `OMARCHY_SETUP_MAPPINGS_DIR`). `apps.json` schema: `{ "schema_version": 1, "packages": { "<canonical_id>": "<arch_pacman_pkg>" } }`. `fonts.json` schema: `{ "schema_version": 1, "fonts": { "<source_font>": { "name": "<nerd_font_name>", "pacman_pkg": "<arch_pkg>" } } }`.
10. **`./omarchy-integration/hooks/cidata-setup-copy.sh` (Create)**: `#!/usr/bin/env bash` (`set -euo pipefail`); resolve `<user>` from `archinstall` user config (`/etc/passwd` UID >= 1000 fallback), mount `blkid -L cidata` (or `CIDATA`) to a temp dir if unmounted, copy `/omarchy-setup/` to `/home/<user>/.local/state/omarchy-setup/` (`chown -R <user>:<user>`, `chmod 0700` dir, `chmod 0600 vault.age`), write `~/.config/hypr/autostart-omarchy-setup.conf` (`exec-once = omarchy-auto-setup phase-a && xdg-terminal-exec omarchy-auto-setup phase-b`), and append `source = ~/.config/hypr/autostart-omarchy-setup.conf` to `~/.config/hypr/hyprland.conf`.
11. **`./omarchy-integration/bin/omarchy-auto-setup` (Create)**: Install to `/usr/local/bin/omarchy-auto-setup`; `#!/usr/bin/env bash` (`set -euo pipefail`) implementing `phase-a | phase-b | run | status | retry | rollback-theme` using `jq`, `age`, `tar`, `pacman`, `mise`, `git`, and `omarchy-theme-set`:
    *   *State Schema (`~/.local/state/omarchy-setup/state.json`, overrideable via `OMARCHY_SETUP_STATE_DIR`)*: `{ "schema_version": 1, "steps": { "phase_a_theme": "pending|completed|failed", "vault_unlock": "pending|completed|skipped|failed", "packages": { "<pkg>": "pending|completed|failed|missing" }, "runtimes": { "<tool>": "pending|completed|failed" }, "repos": { "<remote_url>": "pending|completed|failed|skipped_https" } } }`.
    *   *Phase A (Headless Offline)*: Snapshot `~/.config/omarchy/current/theme.name` to `rollback_theme`, back up `~/.config/hypr/monitors.conf` and `~/.config/waybar/config.jsonc` to `backup/`, generate `~/.config/omarchy/themes/migrated/` from `/usr/share/omarchy/themes/tokyo-night/` (`colors.toml`, `light.mode`, `backgrounds/`), run `omarchy-theme-set "migrated"`, update `position` in `~/.config/waybar/config.jsonc` (`pkill -SIGUSR2 waybar || true`), and write `monitor=,preferred,auto,<scale>` to `~/.config/hypr/monitors.conf` if `display_scale > 1`.
    *   *Phase B (Interactive Terminal)*: Check `network-online.target` (prompt `nmcli`/`iwctl` if offline); prompt once for `vault.age` passphrase (with skip/retry); extract `tar.gz` safely (rejecting `..`/symlinks, setting `0700` `~/.ssh/` and `0600` keys); run `sudo pacman -Sy`, validate via `pacman -Si`, install valid `apps.json`/`fonts.json` packages with `sudo pacman --noconfirm --needed -S`, run `mise install`, clone `auth_type == "ssh"` repos into `$HOME/<target_rel_path>` (skipping existing `.git` dirs and logging `https` repos), update `state.json`/`setup.log`, and remove `autostart-omarchy-setup.conf` on completion.
    *   *Phase 3 Gate*: `bash -n ./omarchy-integration/hooks/cidata-setup-copy.sh ./omarchy-integration/bin/omarchy-auto-setup && shellcheck ./omarchy-integration/hooks/cidata-setup-copy.sh ./omarchy-integration/bin/omarchy-auto-setup`

### Phase 4: Unit & Integration Tests

12. **Scanner Go Unit Tests (Create)**:
    *   `./scanner/internal/preflight/preflight_test.go`: Assert dirty repo detection, HTTPS credential helper flagging, and mock firmware output.
    *   `./scanner/internal/adapters/adapters_test.go`: Assert Windows Terminal JSONC + Registry fixtures, WSL2 UTF-16LE parsing and repo deduplication, and Linux GNOME/Alacritty fixture parsing.
    *   `./scanner/internal/secrets/vault_test.go`: Assert `age -p` encrypt/decrypt round-trip, Windows `.gitconfig` stripping, allowlisted AI configs, and non-allowlisted file exclusion.
13. **`./omarchy-integration/tests/test_auto_setup.sh` (Create)**: Test harness in a temp `$HOME` overriding `OMARCHY_SETUP_MAPPINGS_DIR`, `OMARCHY_SETUP_STATE_DIR`, and `PATH` stubs for `sudo`, `pacman`, `mise`, `omarchy-theme-set`, `nmcli`, and `git` (with `--passphrase-file` test input) to assert Phase A + `rollback-theme`, Phase B `age -d` extraction + `0600` SSH permissions, and partial package failure `state.json` + idempotent `retry`.
    *   *Phase 4 Gate*: `cd scanner && go test ./... && cd .. && bash ./omarchy-integration/tests/test_auto_setup.sh`

### Phase 5: Documentation

14. **`./README.md` (Create)**: Document building `omarchy-scan` for Windows/Linux, usage with a `cidata` USB, and `omarchy-auto-setup` commands.
15. **`./omarchy-auto-setup-research.md` (Modify)**: Update the note at line 48 (under `## Proposed Feature`) to reference [docs/designs/omarchy-auto-setup.md](./docs/designs/omarchy-auto-setup.md).
    *   *Phase 5 Gate*: Verify all markdown links in `README.md`, `omarchy-auto-setup-research.md`, and `docs/designs/omarchy-auto-setup.md` resolve.
