# Stage 6: Comprehension Test (`comprehension_report.md`)

**Target:** `docs/designs/omarchy-auto-setup.md` (`FeatureRange: 1..171`, `DetailedRange: 172..214`)

---

## Paraphrase: FeatureRange (lines 1–171)

### What this proposes
The document proposes a two-stage migration system for moving a developer's environment from Windows (including WSL2) or another Linux distribution to Omarchy (Arch Linux + Hyprland). A static Go CLI (`omarchy-scan`) runs on the source OS to perform pre-flight firmware/repository checks, capture high-level app, runtime, Git, and visual intent into versioned JSON files (`setup_profile.json`, `style_profile.json`, and `backgrounds/`), and seal sensitive files (SSH keys, `.gitconfig`, and allowlisted AI agent configs) into a passphrase-encrypted `vault.age` archive inside a `cidata` volume or local directory. During installation, `archinstall` only copies the optional bundle to `~/.local/state/omarchy-setup/` and registers a first-login Hyprland autostart hook. At first login, `omarchy-auto-setup` applies the generated theme, Waybar preset, and display scaling offline (Phase A), then runs an interactive terminal wizard (Phase B) to connect Wi-Fi if needed, unlock `vault.age`, install `pacman` packages and `mise` runtimes, and clone SSH Git repositories with checkpointed retry and theme rollback.

### How the existing system works, per this document
Currently, migrating to Omarchy requires an estimated 1–3 hours of manual post-install work, and Omarchy's existing unattended `cidata` mechanism only configures base system settings. Omarchy uses `/usr/share/omarchy/themes` templates (`colors.toml`, `light.mode`, `backgrounds/`) and `omarchy-theme-set` for theming, and relies on curated Hyprland, Waybar, Ghostty, and Chromium defaults that break if raw `~` or `.config` files are copied across OSes. Users flash the Omarchy ISO using external tools and install via `archinstall`.

---

## Paraphrase: DetailedRange (lines 172–214)

### What this proposes
The detailed plan organizes implementation into 5 incremental phases across `./schemas/`, `./scanner/`, `./omarchy-integration/`, and top-level documentation (`setup_profile.schema.json`, `style_profile.schema.json`, `omarchy-scan`, `source_apps.json`, `apps.json`, `fonts.json`, `cidata-setup-copy.sh`, `omarchy-auto-setup`, Go unit tests, mocked bash integration tests, `README.md`, and updating `./omarchy-auto-setup-research.md`).

### How the existing system works, per this document
The detailed plan assumes the target Omarchy environment uses `archinstall` with chroot/post-install hooks, `cidata`/`CIDATA`-labeled volumes detectable via `blkid`, Hyprland `exec-once` config drop-ins, `/usr/share/omarchy/themes/` templates, `omarchy-theme-set`, Waybar presets, `pacman`, `mise`, `nmcli`/`iwctl`, and an existing `./omarchy-auto-setup-research.md` file in the repository.

---

## Comprehension Findings (0 Blockers)

1. **[Major] Target Install Paths & `archinstall` Hook Wiring** (`Technical Plan §3` line 107, `Phase 3` lines 197–198): Specify where `omarchy-auto-setup` and `mappings/*.json` are installed on the target OS (`/usr/local/bin/`, `/usr/share/omarchy-setup/mappings/`) and how `archinstall` invokes `cidata-setup-copy.sh`.
2. **[Major] Omarchy Config Mechanisms** (`lines 13, 26, 54, 107–108, 197, 199`): Briefly define `omarchy-theme-set`, name the exact config files/commands for Waybar `top`/`bottom` presets and `monitor=` scaling (`~/.config/hypr/monitors.conf`), and state how `hyprland.conf` sources `autostart-omarchy-setup.conf`.
3. **[Major] Runtime Detection in Source Adapters** (`lines 27, 92–93, 101, 188–189`): Explicitly state how `omarchy-scan` discovers `runtimes` (`mise` keys/versions) on Windows/WSL2 and Linux.
4. **[Major] Phase A vs. Terminal Launch Timing** (`lines 13, 54, 108–109, 197–200`): Clarify whether `exec-once` runs Phase A headlessly before spawning the terminal for Phase B, or opens the terminal immediately for both phases.
5. **[Nit] `fonts.json` Scope** (`lines 108, 196, 199`): Clarify whether `fonts.json` maps strictly to base-ISO fonts for Phase A or also installs font packages in Phase B.
6. **[Nit] `~/.ssh/` Permissions & Autostart Cleanup** (`lines 111, 200`): Specify `0700` for `~/.ssh/` and `0600` for private keys, and clarify autostart drop-in removal after first `run` pass.
7. **[Nit] Research Doc Context** (`line 214`): Briefly describe `./omarchy-auto-setup-research.md`.
