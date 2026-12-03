# Omarchy Setup Scanner & Auto-Config (v1)

* **Author:** Prof-bilal
* **Date:** 2026-12-03

## Overview

This feature helps users migrating from Windows or other Linux distributions move to Omarchy without manually rebuilding their environment from scratch. A pre-install scanner on the user's current machine captures high-level setup intent—desktop/dock/terminal visual style, core development runtimes and apps, git project remotes, AI agent configurations, and hardware/firmware readiness—into a portable `cidata` bundle alongside a single passphrase-encrypted vault for portable credentials (SSH keys, git config, optional Wi-Fi credentials, and optional API keys). A modified Omarchy `cidata` and first-boot pipeline then installs mapped Arch packages, generates and registers a matching Omarchy theme via `omarchy-theme-set`, unlocks the vault once on first login, and clones the user's repositories unattended.

## Analysis

### Real-World Migration Complaints & Edge Cases (Reddit, Hacker News, GitHub)

Research across `r/omarchy`, `r/archlinux`, `r/hyprland`, and Hacker News surfaced recurring failure modes that v1 must explicitly guard against:

1. **BIOS/UEFI & USB Flashing Failures**: Omarchy ISO users frequently hit boot/install blocks from **Secure Boot** being enabled, storage controllers set to **RAID/RST instead of AHCI**, and hybrid USB partition corruption from third-party flashers. The pre-install scanner must run a firmware/disk pre-flight check on Windows/Linux and warn the user *before* they reboot.
2. **Broken Theme Menus & Schema Drift After Restores**: Manually copying `~/.config` or `~` backups into Omarchy breaks theme menus, Ghostty tab themes, and Chromium extension manifests, while Omarchy updates occasionally change `colors.toml` or Hyprland config syntax. Generated themes must be built against the target system's `/usr/share/omarchy/themes` base template and applied using `omarchy-theme-set "<ThemeName>"` rather than overwriting core Omarchy config directories.
3. **Install Hangs & "Blank Screen" Paralysis**: `r/omarchy` users report installer hangs during Neovim plugin setup and network steps, while Windows migrants to Hyprland struggle with unfamiliar `Super + Key` shortcuts and Wayland quirks (NVIDIA hybrid graphics, HiDPI/4K XWayland scaling, and `xdg-desktop-portal-hyprland` screen sharing). Moving heavy network hydration out of `archinstall` into an idempotent, visible first-login runner—and capturing source display DPI/GPU vendor during scanning—prevents silent hangs and misconfigured displays.
4. **Fighting Opinionated Dotfiles**: Both `r/omarchy` and Hacker News users warn against copying raw dotfile repos or using heavy Ansible playbooks for `$HOME` state. Emitting a clean Intermediate Representation (`setup_profile.json` + `style_profile.json`) or using `chezmoi` + `age` keeps user intent separate from Omarchy's internal scripts.

### Core Contradictions & Inventive Resolutions

1. **Unattended Installation vs. Passphrase-Protected Secrets**
   * *Contradiction*: Storing raw SSH keys or API tokens on a FAT32 `cidata` USB drive exposes secrets, while prompting for a passphrase inside `archinstall` breaks unattended OS installation. Tying vault encryption to the target LUKS disk password also fails because the target LUKS password may not exist when scanning the old machine.
   * *Resolution (Segmentation & Inversion)*: Split system installation from user-space credential hydration. `archinstall` stays completely unattended and fast: it installs the base OS and copies the `cidata` bundle to disk. On first interactive login, a user-space setup wizard prompts once for the standalone vault passphrase (encrypted with `age -p`), places SSH keys/tokens, and triggers background cloning. If the user skips or mistypes the passphrase, the desktop still boots normally and exposes a single re-runnable command to retry later.

2. **Cross-Platform Fidelity vs. Omarchy Target Stability**
   * *Contradiction*: Windows and diverse Linux desktops do not share config formats, package names, or window-manager models with Omarchy (Hyprland + Waybar). Copying raw `.zshrc`, GTK configs, or Windows UI layouts directly breaks Omarchy's opinionated defaults.
   * *Resolution (Canonical Intermediate Representation)*: Enforce a strict two-stage boundary. Source-OS scanners (Windows + Linux in v1) emit only OS-agnostic intent (`setup_profile.json` and `style_profile.json` with `schema_version`), never Arch package names or Hyprland files. On the Omarchy side, a target adapter maps canonical app IDs to official Arch packages, generates a native Omarchy theme from `/usr/share/omarchy/themes` templates (`colors.toml`, `light.mode`, `backgrounds/`, plus `matugen`/`pywal` fallback from the copied wallpaper) and activates it via `omarchy-theme-set`, maps font families to Arch-available Nerd Font fallbacks, and selects a tested Waybar layout preset (e.g., top bar vs. bottom dock).

3. **Fast Boot Readiness vs. Network-Bound Hydration**
   * *Contradiction*: Installing packages, compiling AUR builds, and cloning multiple git repositories over Wi-Fi can stall or fail mid-run, risking a half-configured system.
   * *Resolution (Extraction & Idempotent Retry)*: Apply the offline visual theme and display scaling immediately so the desktop is usable right away. Run network-bound package installation and repository cloning through an idempotent, checkpointed runner (logging to `/var/log/omarchy-auto-setup.log`) that gates on `network-online.target`, treats per-package or per-repo failures as non-fatal, and lets the user resume failed items later.

4. **AI Agent Configs vs. Credential Isolation**
   * *Contradiction*: Tools like `~/.claude/`, `~/.cursor/`, and `~/.vibe/` often mix benign settings and OS-specific paths (`C:\Users\...`) with plaintext API keys inside the same config files.
   * *Resolution (Extraction & Symbolic References)*: During scanning, strip detected secrets into the `age` vault and replace them in the unencrypted manifest with symbolic references (`vault://<key_name>`), while normalizing home-relative paths. Rehydrate them into the target configs only after vault unlock.

### Key Decisions & Trade-Offs Resolved

* **Drop macOS from v1**: Cutting macOS removes Gatekeeper/TCC Full Disk Access friction, binary plist/Keychain parsing, and `.heic` wallpaper conversion from v1, focusing engineering effort on Windows (including WSL2) and Linux.
* **Single-USB Hybrid Handoff (with Two-USB Fallback)**: Combining the Omarchy ISO and the `cidata` partition on a single bootable USB stick is the primary target UX so migrating users only need one drive, while still supporting a standalone `cidata` USB as a fallback if third-party flashers interfere.
* **Pre-Flight Readiness & Summary Before Sealing**: Before writing the `cidata` bundle, the scanner checks Secure Boot / AHCI storage mode / GPU vendor / display DPI and prints a plain-English manifest showing mapped Arch packages, skipped/unmapped apps, dirty/local-only git repos, repos using non-portable HTTPS auth (e.g., Windows Credential Manager), and the exact list of files entering the `age` vault.
* **Curated Arch Packages + `mise` Runtimes**: `pacman` holds a single database lock and AUR builds can prompt or fail interactively; v1 restricts unattended installs to curated official Arch packages and `mise` for language runtimes (`node`, `python`, `go`, `rust`).

### Ideal Final Result

A Windows or Linux user runs a single standalone scanner, resolves any flagged Secure Boot/AHCI/dirty-repo warnings from a clear pre-flight summary, enters one passphrase to seal portable credentials into an `age` vault, and writes the bundle to a single bootable Omarchy + `cidata` USB drive. After an unmodified-speed Omarchy install, they log in to a desktop that already carries their wallpaper, color palette, font, display scaling, and bar placement, enter their vault passphrase once, and watch their dev runtimes, core apps, AI configs, and git repositories finish hydrating reliably in the background.

## Goals vs. Non-Goals

* **In-Scope Goals (v1):**
  * Pre-install scanner for Windows (including WSL2) and Linux outputting a versioned, declarative `setup_profile.json` + `style_profile.json` + copied wallpaper asset.
  * Pre-flight firmware/hardware checks (Secure Boot, AHCI vs. RAID, GPU vendor, display DPI/scaling) and pre-wipe repo/secret audit.
  * Single-USB hybrid (`Omarchy ISO + cidata` partition) output, with fallback support for a separate `cidata` USB.
  * Curated canonical mapping for core dev runtimes (managed via `mise`) and core apps (mapped to official Arch `pacman` packages).
  * High-level visual migration: wallpaper, dark/light mode, terminal color palette/font (with Nerd Font fallbacks), and high-level bar/dock placement preset generated against `/usr/share/omarchy/themes` and applied via `omarchy-theme-set`.
  * Git project remote capture (with pre-wipe warnings for dirty/local-only repos and HTTPS Credential Manager auth) and unattended post-unlock cloning.
  * AI agent config scaffolding (`~/.claude/`, `~/.cursor/`, `~/.vibe/`) with secrets extracted into an `age`-encrypted local vault.
  * Optional Wi-Fi credential export into the `age` vault (or interactive prompt if offline on first boot).
  * Additive, optional `cidata` extension + idempotent first-boot/first-login runner with `/var/log/omarchy-auto-setup.log`, retry, and default-theme rollback.

* **Out-of-Scope Non-Goals (v1):**
  * macOS support (deferred to v2).
  * Browser profiles, extensions, cookies, and OS-locked desktop/browser sessions (Windows DPAPI).
  * Arbitrary `dotfiles.tar.gz` archives, custom `setup_script.sh` execution, or 1:1 pixel replication of Windows taskbar / Linux DE panels.
  * Full system/user file backup of non-git directories or uncommitted local work.
  * Global language-package dumps (`npm list -g`, `pip freeze`, `gem list`) and unattended AUR compilation.
  * Cloud sync or remote encrypted storage for setup profiles.

## Alternatives Weighed

* **Keeping macOS in v1**: Rejected by author after review because macOS TCC permissions, binary plists, `.heic` wallpapers, and Keychain integration add high cost and fragility for v1.
* **Two-USB-Only Handoff**: Rejected as the primary UX because requiring two separate USB drives adds hardware friction and user confusion; kept only as a fallback.
* **Raw Cross-OS Dotfile & Session Copying**: Rejected because OS-locked sessions (DPAPI) cannot decrypt on Linux, and restoring raw `~`/`.config` files breaks Omarchy theme menus, Ghostty tabs, and Chromium manifests.
* **Skipping Secrets Completely in v1**: Rejected by author because skipping SSH keys and git credentials breaks unattended cloning of private repositories.
* **Encrypting Secrets with Target LUKS Disk Password**: Rejected because the target disk encryption password may not exist during pre-install scanning on the old machine, and coupling `cidata` to LUKS breaks when disk encryption is disabled or changed.
* **Custom Encryption Vault Format**: Rejected in favor of standard `age -p` passphrase encryption to avoid custom cryptography bugs and key-derivation maintenance.

## Key Decisions & Staging for Next Steps

1. **v1 Platform Scope**: Windows (native + WSL2) and Linux only; macOS deferred to v2.
2. **Two-Stage Architecture**: Separate OS-agnostic scanning (emitting versioned `setup_profile.json` + `style_profile.json`) from Omarchy-side resolution (Arch `pacman` + `mise` + native Omarchy `omarchy-theme-set` / Waybar presets).
3. **Delivery & Execution Boundary**: Single-USB hybrid (`ISO + cidata`) primary target with pre-flight Secure Boot/AHCI checks; keep `archinstall` untouched beyond copying the optional `cidata` bundle; run visual theme and display scaling immediately offline, and run `age` vault unlock, package installs, and git clones via an idempotent first-login runner with `/var/log/omarchy-auto-setup.log` and single-command retry/rollback.
4. **Open Decisions to Lock in `/egm-draft`**:
   * Exact scanner implementation language/distribution (e.g., single static Go or Rust binary) and exact `setup_profile.json` / `style_profile.json` schemas.
   * Exact hybrid USB creation mechanics on Windows and Linux (partitioning/labeling `cidata` alongside the Omarchy ISO without Rufus/Etcher corruption).
   * Exact list of supported v1 terminals, Linux DEs, and curated Arch/`mise` package mappings.
