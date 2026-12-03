# Omarchy Setup Scanner & Auto-Config (v1)

*   **Author:** Prof-bilal
*   **Status:** Draft
*   **Date:** 2026-12-03

--------------------------------------------------------------------------------

## Overview

Omarchy Setup Scanner & Auto-Config (v1) enables developers migrating from Windows (including WSL2) or other Linux distributions to move their working environment to Omarchy without manually reconfiguring themes, development runtimes, AI coding agents, and Git repositories. A standalone pre-install scanner captures high-level setup intent into a versioned `cidata` bundle and seals portable credentials into a single passphrase-encrypted `age` vault. A modified Omarchy `cidata` and first-login pipeline then installs mapped Arch packages, generates and activates a matching Omarchy theme via `omarchy-theme-set`, unlocks the vault once on first login, and clones repositories unattended.

## The Problem

1. **High Migration Cost**: Switching from Windows or another Linux distro to Omarchy currently requires 1–3 hours of manual post-install work: reinstalling language runtimes and tools, cloning repositories, reconfiguring AI agents (`~/.claude/`, `~/.cursor/`, `~/.vibe/`), and recreating visual preferences.
2. **Existing `cidata` Limitations**: Omarchy's current unattended `cidata` mechanism only handles base system settings (`user_configuration.json`, `user_credentials.json`, `authorized_keys`, `tailscale_authkey`). It does not carry user-space tools, visual styling, AI configurations, or Git projects.
3. **Real-World Migration Failure Modes**:
   * **Pre-Boot Firmware Traps**: Windows users frequently hit ISO boot and installer hangs caused by Secure Boot being enabled, storage controllers set to RAID/RST instead of AHCI, or corrupted partition tables from third-party USB flashers.
   * **Broken Configs & Theme Menus**: Copying raw `~` or `.config` files across OSes breaks Omarchy's theme menus, Ghostty tab themes, and Chromium extension manifests, and conflicts with Omarchy's Hyprland/Waybar defaults.
   * **Installer Hangs & Unattended Secret Exposure**: Running heavy package installs or `git clone` inside `archinstall` risks stalling the installer, while storing plaintext SSH keys or API tokens on a FAT32 `cidata` drive exposes credentials.

**Proposed Solution**: Separate OS-agnostic scanning (Windows + Linux in v1) from Omarchy-side resolution. Emit a canonical intermediate representation (`setup_profile.json` + `style_profile.json`) plus a passphrase-encrypted `vault.age` onto a single hybrid `Omarchy ISO + cidata` USB drive (with a two-USB fallback), keep `archinstall` fast and untouched beyond copying the bundle, and run visual application + vault unlock + package/repo hydration through an idempotent first-login runner.

## Goals

*   Capture high-level visual preferences (wallpaper asset, light/dark mode, terminal color palette/font, bar/dock placement) from Windows and Linux and generate a compatible Omarchy theme from `/usr/share/omarchy/themes` templates, applied via `omarchy-theme-set`.
*   Capture core development runtimes (for `mise`), core desktop/CLI apps (mapped to curated official Arch `pacman` packages), Git repository remotes, and AI agent configs (`~/.claude/`, `~/.cursor/`, `~/.vibe/`).
*   Run pre-flight firmware and repository checks (Secure Boot, AHCI vs. RAID, GPU vendor, display DPI/scaling, dirty/local-only git repos, HTTPS Credential Manager auth) and present a plain-English summary before sealing the USB bundle.
*   Keep portable secrets (SSH keys, `.gitconfig`, optional Wi-Fi credentials, extracted AI API keys) out of plaintext `cidata` files by sealing them in a single `age -p` encrypted vault (`vault.age`).
*   Deliver the bundle on a single hybrid `Omarchy ISO + cidata` USB drive (with standalone `cidata` USB fallback) without slowing down Omarchy's base ISO boot or `archinstall`.
*   Execute first-login hydration idempotently with persistent logging (`/var/log/omarchy-auto-setup.log`), non-fatal per-package/per-repo handling, single-command retry, and default-theme rollback.

## Non-Goals

*   **macOS support in v1**: Deferred to v2 to avoid Gatekeeper/TCC Full Disk Access, binary plist, `.heic` wallpaper, and Keychain complexity in v1.
*   **Browser profiles and OS-locked sessions**: Browser extensions, cookies, and Windows DPAPI-protected app sessions cannot transfer across OSes and are excluded.
*   **Raw dotfile archives and custom install scripts**: Arbitrary `dotfiles.tar.gz` and `setup_script.sh` execution are excluded because they break Omarchy's curated defaults.
*   **Uncommitted local file backup**: Non-git directories and unpushed local changes are not backed up (users are warned pre-wipe instead).
*   **Global package dumps and unattended AUR builds**: `npm list -g`, `pip freeze`, `gem list`, and automated AUR compilation are excluded from v1.
*   **Cloud sync**: All scanning, vault storage, and restoration remain strictly local.

## Open Questions

*   **Scanner Language & Distribution**: Which language/build target (e.g., single static Go or Rust binary) will be used to ship zero-dependency Windows and Linux scanner executables?
*   **Hybrid USB Creation Mechanics**: How will the scanner write and partition a single hybrid `Omarchy ISO + cidata` USB drive reliably on Windows and Linux without corrupting the ISO boot sector?
*   **Supported v1 Adapters**: Which exact Windows/Linux terminals, Linux desktop environments (e.g., GNOME, KDE, Hyprland/Sway), and curated Arch/`mise` package mappings will be supported in v1?

## Critical User Journeys (CUJs)

### CUJ 1: Pre-Install Scan & Bundle Creation (Windows or Linux)

*   **Given**: A user on Windows (native or WSL2) or Linux wants to migrate to Omarchy and inserts a target USB drive.
*   **When**: The user runs the standalone scanner, reviews the pre-flight report (firmware/BIOS readiness, mapped vs. skipped apps, visual approximations, dirty/HTTPS-only git repos, and secret paths), confirms inclusion, and enters one vault passphrase.
*   **Then**: The scanner writes `setup_profile.json`, `style_profile.json`, the copied wallpaper under `backgrounds/`, and `vault.age` to the `cidata` partition alongside the Omarchy ISO (or to a separate `cidata` USB fallback) without modifying any files on the source OS.

### CUJ 2: Unattended Install & First-Login Hydration (Omarchy)

*   **Given**: The user boots the target machine from the Omarchy + `cidata` USB drive and completes unattended `archinstall`.
*   **When**: The system reboots and the user logs into Omarchy for the first time.
*   **Then**: Omarchy immediately applies the generated theme (via `omarchy-theme-set`), bar layout preset, and display scaling offline; prompts once in the first-login wizard to unlock `vault.age` (connecting Wi-Fi first if needed); installs curated Arch packages and `mise` runtimes non-fatally; restores AI agent configs with injected secrets; and clones approved Git repositories in the background while logging progress to `/var/log/omarchy-auto-setup.log`.

### CUJ 3: Partial Failure Recovery & Theme Rollback

*   **Given**: A network drop, wrong vault passphrase, or unreadable generated theme occurs during first-login hydration.
*   **When**: The user cancels the passphrase prompt, a package/repo fails, or the user runs the recovery/rollback command.
*   **Then**: The desktop remains usable, failed items are recorded in `/var/log/omarchy-auto-setup.log` for idempotent retry via a single CLI command, and the user can revert to the default Omarchy theme in one command.

--------------------------------------------------------------------------------

## Technical Plan (Architecture)

The system uses a **two-stage architecture** separated by a strict, versioned Intermediate Representation (IR). Source-OS scanners never emit Arch package names or Hyprland/Waybar files; they emit normalized intent that an Omarchy-side resolver translates into native Arch/Omarchy configuration.

```mermaid
flowchart LR
    subgraph SourceOS["Source Machine (Windows + WSL2 / Linux)"]
        Scan["Pre-Install Scanner"] --> Preflight["Pre-Flight Checks<br/>(Secure Boot, AHCI, Dirty Repos, Auth)"]
        Preflight --> SecretExt["Secret Extractor<br/>(SSH, Git, Wi-Fi, AI Keys)"]
        Scan --> IR["setup_profile.json<br/>style_profile.json<br/>backgrounds/"]
        SecretExt --> Vault["vault.age<br/>(age -p)"]
    end

    subgraph Media["Bootable Media (Hybrid ISO + cidata / 2nd USB)"]
        IR --> Bundle["cidata:/omarchy-setup/"]
        Vault --> Bundle
    end

    subgraph TargetOS["Target Machine (Omarchy)"]
        Bundle --> Archinstall["archinstall Hook<br/>(Copy bundle to /var/lib/omarchy-setup/)"]
        Archinstall --> Offline["First-Login Offline Phase<br/>(omarchy-theme-set, Waybar preset, DPI scale)"]
        Archinstall --> Online["First-Login Online Phase<br/>(Wi-Fi -> age unlock -> pacman + mise -> git clone)"]
    end
```

### 1. Pre-Install Scanner (Windows + WSL2 & Linux)

*   **OS Adapters (Thin Extractors)**:
    *   *Windows*: Reads Registry (`HKCU\Control Panel\Desktop` for wallpaper/DPI, `StuckRects3` for taskbar position), Windows Terminal `settings.json`, Winget/Scoop app lists, `~/.ssh`, `~/.gitconfig`, AI agent dirs (`~/.claude/`, `~/.cursor/`, `~/.vibe/`), and `~/Projects/` / `~/code/`. Optionally enumerates WSL2 distros via `wsl.exe -l -q` and scans `\\wsl$\<distro>\home\<user>\` for Linux-side repos, SSH keys, and AI configs.
    *   *Linux*: Reads GNOME (`gsettings`/`dconf`), KDE (`kdeglobals`), or Hyprland/Sway configs for wallpaper, color scheme, font, and panel position; reads Alacritty/Kitty/Ghostty terminal palettes; reads `pacman`/`apt`/`dnf`/`flatpak` explicit app lists; and scans `$HOME` dev directories.
*   **Pre-Flight Auditor**: Checks UEFI Secure Boot state, storage controller mode (AHCI vs. RAID/RST), GPU vendor (NVIDIA/AMD/Intel), display DPI/scaling, uncommitted/unpushed Git repos, and repos using OS-locked HTTPS credential helpers (`manager`/`osxkeychain`). Prints a plain-English summary and requires explicit user confirmation before sealing the bundle.
*   **Secret Extractor**: Strips API keys/tokens detected in AI agent configs (`~/.claude/`, `~/.cursor/`, `~/.vibe/`) into the encrypted vault, replacing them in `setup_profile.json` with `vault://<key_name>` references and rewriting OS-specific home prefixes (`C:\Users\<name>\`) to `$HOME`.

### 2. `cidata` Bundle Contract

All new files live under `cidata:/omarchy-setup/` and remain strictly optional so existing `cidata` unattended installs (`user_configuration.json`, `user_credentials.json`) behave identically when absent.

*   **`setup_profile.json`** (`schema_version: 1`):
    *   `source_os`: `windows | linux`, `hardware`: `{ gpu_vendor, display_scale }`
    *   `canonical_apps`: list of OS-agnostic app IDs (e.g., `neovim`, `docker`, `ripgrep`)
    *   `runtimes`: `mise`-compatible tool/version map (e.g., `node: "22"`, `python: "3.12"`, `go: "1.23"`)
    *   `git_repos`: list of `{ remote_url, target_rel_path, branch, auth_type }`
    *   `ai_configs`: list of `{ tool, rel_path, content_template }` using `vault://` placeholders
*   **`style_profile.json`** (`schema_version: 1`):
    *   `mode`: `dark | light`, `wallpaper_file`: relative path under `backgrounds/`
    *   `font_family`, `font_size`, `bar_position`: `top | bottom`
    *   `palette`: `{ bg, fg, accent, color0..color15 }` (extracted from terminal config or derived on target via `matugen`/`pywal` from wallpaper)
*   **`vault.age`**: Standard `age -p` passphrase-encrypted tarball containing `~/.ssh/*`, `~/.gitconfig`, optional Wi-Fi `NetworkManager`/`iwd` profile, and extracted AI API keys.

### 3. Modified Omarchy `cidata` & First-Login Runner

*   **`archinstall` Hook (Unattended, Zero Added Network Wait)**: Detects `cidata:/omarchy-setup/`, copies the bundle to `/var/lib/omarchy-setup/` (permissions `0700` for `vault.age`), and enables a first-login user service (`omarchy-auto-setup.service`) without running `pacman`, `mise`, or `git clone` inside `archinstall`.
*   **Phase A — Immediate Offline Setup (First Login)**:
    1.  Snapshots the active default Omarchy theme name for single-command rollback.
    2.  Generates a new theme under `~/.config/omarchy/themes/migrated/` using `/usr/share/omarchy/themes/` base templates, populates `colors.toml`, `light.mode`, `backgrounds/`, and maps `font_family` through a curated Arch Nerd Font fallback table.
    3.  Activates the theme via `omarchy-theme-set "migrated"`, applies the Waybar `top`/`bottom` preset, and writes `monitor=...,scale` if HiDPI was detected.
*   **Phase B — Interactive Unlock & Background Hydration**:
    1.  Checks `network-online.target`; if offline, prompts the user to connect Wi-Fi (or imports the Wi-Fi profile from `vault.age` once unlocked).
    2.  Prompts once in the first-login terminal wizard for the `vault.age` passphrase (with retry and a "skip for now" option that never blocks desktop access).
    3.  Runs `pacman --noconfirm --needed` for mapped official Arch packages (each package failure is logged and non-fatal) and `mise install` for runtimes.
    4.  Restores AI agent configs with `vault://` values substituted, sets `known_hosts` (`accept-new` with consent), and clones `git_repos` asynchronously.
    5.  Records per-step checkpoints and errors in `/var/log/omarchy-auto-setup.log`, exposing `omarchy-auto-setup status | retry | rollback-theme`.

--------------------------------------------------------------------------------

## Alternatives Considered

### Alternative A: Include macOS Support in v1

*   **Pros**: Covers all three major desktop platforms at launch.
*   **Cons**: Requires handling macOS TCC/Full Disk Access permissions, parsing binary property lists and Keychain secrets, and converting `.heic`/dynamic wallpapers, which triples scanner surface area and testing cost.
*   **Reason for Rejection**: Rejected by author: macOS platform friction adds high engineering cost and fragility for v1; deferred to v2 so v1 can focus on Windows (including WSL2) and Linux.

### Alternative B: Two-USB-Only Handoff

*   **Pros**: Avoids writing a `cidata` partition alongside the Omarchy ISO on a single drive, eliminating hybrid partition-table edge cases.
*   **Cons**: Forces every migrating user to own and manage two separate USB drives during installation.
*   **Reason for Rejection**: Rejected as the primary UX because requiring two USB drives adds hardware friction and user confusion; retained only as a fallback when users already have a flashed Omarchy ISO USB.

### Alternative C: Raw Cross-OS Dotfile & Session Copying (`dotfiles.tar.gz` + `setup_script.sh`)

*   **Pros**: Captures every user file verbatim without needing an intermediate schema.
*   **Cons**: OS-locked sessions (Windows DPAPI) cannot decrypt on Linux, and restoring raw `~`/`.config` files overwrites Omarchy defaults—breaking theme menus, Ghostty tab themes, and Chromium extension manifests.
*   **Reason for Rejection**: Rejected because verbatim dotfile/session restores break Omarchy's curated Hyprland/Waybar setup and fail across OS security boundaries.

### Alternative D: Skip All Secrets & Credentials in v1

*   **Pros**: Eliminates cryptography, passphrase prompts, and secret-hygiene risk on `cidata`.
*   **Cons**: Unattended cloning of private Git repositories fails on first boot, forcing users to manually re-authenticate and clone projects after install.
*   **Reason for Rejection**: Rejected by author: skipping SSH keys and git credentials breaks unattended private repository migration, leaving a primary setup bottleneck unresolved.

### Alternative E: Encrypt Secrets with the Target LUKS Disk Password

*   **Pros**: Reuses a single disk encryption passphrase so the user does not manage a separate vault passphrase.
*   **Cons**: During pre-install scanning on the old machine, the target machine's LUKS passphrase may not exist yet, and coupling `cidata` secrets to LUKS breaks if disk encryption is disabled or changed.
*   **Reason for Rejection**: Rejected because pre-install scanning cannot depend on target-disk LUKS state.

### Alternative F: Custom Encryption Vault Format

*   **Pros**: Full control over binary layout and metadata headers.
*   **Cons**: Introduces custom key-derivation and cryptographic maintenance risks.
*   **Reason for Rejection**: Rejected in favor of standard `age -p` passphrase encryption, which is audited, cross-platform, and requires no custom crypto code.

--------------------------------------------------------------------------------

## Non-Functional Requirements

*   **Security & Privacy**: No plaintext secrets are written to FAT32 `cidata`. `vault.age` uses audited `age -p` encryption. Decrypted secrets exist only in target user home (`0600` for SSH keys) after first-login unlock, and the user is prompted to eject/wipe the `cidata` USB after import.
*   **Performance & Latency**: Base ISO boot (~5s) and `archinstall` duration are unchanged because package installation and repository cloning are deferred to first login. Offline theme and scaling apply in under 5 seconds at first login.
*   **Rollout & Rollback**: All `cidata:/omarchy-setup/` files are optional and versioned (`schema_version: 1`). Every first-login step is checkpointed and idempotent; `omarchy-auto-setup retry` resumes failed steps, and `omarchy-auto-setup rollback-theme` restores the pre-migration Omarchy theme.

--------------------------------------------------------------------------------

## Detailed Implementation Plan

The implementation is organized into two deliverable modules in this repository: (1) `./scanner/` (a zero-dependency Go CLI compiled to static binaries for Windows and Linux), and (2) `./omarchy-integration/` (the `cidata` hook, systemd user service, curated mapping tables, and `omarchy-auto-setup` CLI to be integrated into Omarchy).

### Target Files to Create/Modify

#### 1. `./schemas/setup_profile.schema.json` (Create)
*   **Type / Scope**: JSON Schema (v1 contract).
*   **Rationale**: Defines the canonical, OS-agnostic `setup_profile.json` contract (`schema_version`, `source_os`, `hardware`, `canonical_apps`, `runtimes`, `git_repos`, `ai_configs`) so scanner adapters and the Omarchy target resolver validate against a single source of truth.

#### 2. `./schemas/style_profile.schema.json` (Create)
*   **Type / Scope**: JSON Schema (v1 contract).
*   **Rationale**: Defines the `style_profile.json` contract (`schema_version`, `mode`, `wallpaper_file`, `font_family`, `font_size`, `bar_position`, `palette`) consumed by the Omarchy theme generator.

#### 3. `./scanner/go.mod` & `./scanner/cmd/omarchy-scan/main.go` (Create)
*   **Type / Scope**: Go CLI Entrypoint.
*   **Rationale**: Provides the single-binary CLI (`omarchy-scan --iso <path> --out <usb-or-dir>`) that orchestrates OS detection, pre-flight checks, interactive manifest confirmation, passphrase prompt, `vault.age` creation, and `cidata` bundle output.

#### 4. `./scanner/internal/preflight/preflight.go` (+ `preflight_windows.go`, `preflight_linux.go`) (Create)
*   **Type / Scope**: Pre-Flight Firmware, Hardware & Git Auditor.
*   **Rationale**: Checks UEFI Secure Boot state, storage controller mode (AHCI vs. RAID/RST), GPU vendor, display DPI/scaling, dirty/unpushed Git repos, and HTTPS Credential Manager remotes before sealing the bundle, preventing post-reboot ISO hangs and unexpected data loss.

#### 5. `./scanner/internal/adapters/windows.go` & `./scanner/internal/adapters/wsl.go` (Create)
*   **Type / Scope**: Windows + WSL2 Source Adapter.
*   **Rationale**: Extracts wallpaper, DPI, and taskbar position from Windows Registry (`HKCU\Control Panel\Desktop`, `StuckRects3`), terminal palette/font from Windows Terminal `settings.json`, Winget/Scoop app IDs, and enumerates WSL2 distros (`wsl.exe -l -q`) to collect Linux-side repos, SSH keys, and AI configs.

#### 6. `./scanner/internal/adapters/linux.go` (Create)
*   **Type / Scope**: Linux Source Adapter.
*   **Rationale**: Extracts wallpaper, dark/light mode, font, and panel position from GNOME (`gsettings`), KDE (`kdeglobals`), and Hyprland/Sway configs, terminal palettes from Alacritty/Kitty/Ghostty, and explicit app lists from `pacman`/`apt`/`dnf`/`flatpak`.

#### 7. `./scanner/internal/secrets/extractor.go` (Create)
*   **Type / Scope**: Secret Scanner, AI Config Templating & `age` Vault Writer.
*   **Rationale**: Scans `~/.claude/`, `~/.cursor/`, and `~/.vibe/`, strips detected API keys into `vault.age` (encrypted via `age -p` / `filippo.io/age` scrypt), replaces them with `vault://<key_name>` placeholders, normalizes home paths to `$HOME`, and packs `~/.ssh/*`, `~/.gitconfig`, and optional Wi-Fi profiles into `vault.age`.

#### 8. `./scanner/internal/usb/writer.go` (+ `writer_windows.go`, `writer_linux.go`) (Create)
*   **Type / Scope**: Hybrid ISO + `cidata` USB Writer.
*   **Rationale**: Writes the Omarchy ISO and appends a FAT32 `cidata` partition containing `/omarchy-setup/` (with fallback to writing `/omarchy-setup/` onto a standalone `cidata`-labeled USB or local directory).

#### 9. `./omarchy-integration/mappings/apps.json` & `./omarchy-integration/mappings/fonts.json` (Create)
*   **Type / Scope**: Curated Target Mapping Tables.
*   **Rationale**: Maps canonical app IDs to official Arch `pacman` package names (and `mise` runtime keys) and maps Windows/Linux proprietary font names (e.g., Consolas, Segoe UI) to Arch-packaged Nerd Font fallbacks.

#### 10. `./omarchy-integration/hooks/cidata-setup-copy.sh` (Modify/Add to Omarchy `cidata` installer)
*   **Type / Scope**: `archinstall` Post-Install Hook.
*   **Rationale**: Detects optional `cidata:/omarchy-setup/`, copies `setup_profile.json`, `style_profile.json`, `backgrounds/`, and `vault.age` (`0700`) to `/var/lib/omarchy-setup/`, and enables `omarchy-auto-setup.service` without slowing down `archinstall`.

#### 11. `./omarchy-integration/systemd/omarchy-auto-setup.service` (Create)
*   **Type / Scope**: First-Login Systemd User Unit.
*   **Rationale**: Triggers `omarchy-auto-setup run` once on first interactive login, gated by a completion stamp file so subsequent logins are no-ops.

#### 12. `./omarchy-integration/bin/omarchy-auto-setup` (Create)
*   **Type / Scope**: First-Login Orchestrator & Recovery CLI (`run | status | retry | rollback-theme`).
*   **Rationale**:
    *   *Phase A (Offline)*: Snapshots current theme, generates `~/.config/omarchy/themes/migrated/` from `/usr/share/omarchy/themes/` templates (`colors.toml`, `light.mode`, `backgrounds/`, or `matugen` fallback), runs `omarchy-theme-set "migrated"`, applies Waybar `top`/`bottom` preset, and writes HiDPI `monitor=...,scale`.
    *   *Phase B (Online)*: Ensures `network-online.target` (prompting for Wi-Fi if offline), prompts once for `vault.age` passphrase (with skip/retry support), installs mapped `pacman` packages and `mise` runtimes non-fatally, rehydrates AI configs, clones `git_repos`, and checkpoints every step to `/var/log/omarchy-auto-setup.log`.

#### 13. `./scanner/internal/.../*_test.go` & `./omarchy-integration/tests/test_auto_setup.sh` (Create)
*   **Type / Scope**: Unit & Integration Tests.
*   **Rationale**: Tests JSON schema validation, AI secret stripping/rehydration round-trips, `age -p` vault encryption/decryption, idempotent checkpoint resume on simulated network/package failure, and `rollback-theme` restoration.

#### 14. `./README.md` & `./omarchy-auto-setup-research.md` (Create / Update)
*   **Type / Scope**: Documentation.
*   **Rationale**: Documents build/usage instructions for `omarchy-scan` and `omarchy-auto-setup`, and links [omarchy-auto-setup-research.md](./omarchy-auto-setup-research.md) to this finalized design.
