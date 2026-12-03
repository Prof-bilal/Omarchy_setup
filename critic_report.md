# Stage 7: Critic Review (`critic_report.md`)

**Target:** `docs/designs/omarchy-auto-setup.md` (`FeatureRange: 1..171`)
**Overall:** **0 Blockers.** Structural Review: **PASS (0 findings)**. Style & Design Critic findings below.

---

## Design Critic (`egm-design`) — 0 Blockers

1. **[Major] Rollback Scope for Display Scaling & Waybar** (lines 31, 60, 108, 168): `rollback-theme` only snapshots/restores `rollback_theme`, not the modified `monitor=` line or Waybar preset. Back up and restore those alongside `rollback_theme`.
2. **[Major] Hyprland `exec-once` Cleanup & Startup Race** (lines 107–108): Specify exact removal/gating of the `exec-once` drop-in and whether Phase A runs before Waybar starts or restarts affected components.
3. **[Major] `pacman` Non-Fatal Transaction & `mise` Availability** (lines 112, 165): Passing all packages to one `pacman -S` call fails the whole transaction if one package is missing; pre-validate with `pacman -Si` (after `pacman -Sy`) and state whether `mise` is pre-installed or installed in Phase B.
4. **[Major] Safe `tar` Extraction & Cross-OS `.gitconfig` Portability** (lines 95, 103, 111, 159): Reject `..`/unexpected symlinks during tar extraction, define retry overwrite behavior, and strip Windows-only `.gitconfig` directives (`credential.helper = manager`, `core.autocrlf = true`, `gpg.program = C:\...`).
5. **[Major] WSL2 Collisions & AI Config Allowlist Consistency** (lines 17, 27, 92, 95): Reconcile directory mentions vs. exact allowlist files across lines 17, 27, and 95; define Windows vs. WSL2 collision precedence; flag OS-specific paths inside MCP/AI configs.
6. **[Nit] Local Directory Delivery, `cidata` Free Space & `ssh-agent`** (lines 30, 46, 113): Note copying local dir to `cidata:/omarchy-setup/`, check FAT32 free space, and note `ssh-agent` for passphrase-protected SSH keys.

---

## Structural Reviewer (`egm-structural`) — PASS

* **0 Blockers, 0 Majors, 0 Nits.** All required sections, heading hierarchy, Mermaid syntax, and list formatting pass `feature-spec-standard.md`.

---

## Style Reviewer (`egm-style`) — 0 Blockers

1. **[Major] Uncalibrated Time Estimate** (line 17): Specify baseline workload for "1–3 hours" or drop the range.
2. **[Major] Overstated Leak Claim** (line 141): Narrow "eliminates plaintext leak risk" to "prevents plaintext AI config secrets from being written to `cidata`."
3. **[Major] Uncited "Audited" Claim** (lines 153, 159): Cite a specific `age` audit or drop "audited."
4. **[Major] Rollback Terminology** (line 31 vs. 60, 108, 161): Use "pre-migration theme rollback" consistently instead of "default-theme rollback."
5. **[Major] Risk/Mitigation Alignment** (line 168): Align "Hardware/Driver Mismatches" with its display/connector mitigation.
6. **[Nit]** Tighten "high-level visual preferences" / "core" (lines 26–27), "established"/"curated" (lines 36, 39, 135), 73-word CUJ 2 sentence (line 54), IR jargon (line 66), dramatic phrasing (lines 122, 129, 147), and "huge monorepos" / missing article (line 167).
