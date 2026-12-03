# Stage 8: Intermediate Zoom Out Audit (`intermediate_zoom_out_report.md`)

**Target:** `docs/designs/omarchy-auto-setup.md`
**Context Audited:** `zoom_out_report.md`, `comprehension_report.md`, `critic_report.md`

**Summary:** None of Stage 5's simplification blockers have been addressed in `docs/designs/omarchy-auto-setup.md` yet. Several Stage 6 (Comprehension) and Stage 7 (Critic) findings ask to specify and expand over-engineered v1 subsystems (hybrid ISO flashing, two-pass theme/font generation, Wi-Fi profile extraction) instead of cutting them.

---

### 1. Stage 5 Simplification Blockers Still Unaddressed

1. **[Blocker] Custom Cross-Platform Raw USB ISO Flasher & Hybrid Partitioner** (`Goals` line 30, `Open Questions` line 45, `Detailed Implementation Plan §8` lines 217–219)
   * Writing raw block devices across Windows and Linux (`writer_windows.go`, `writer_linux.go`) is fragile and unnecessary when users can flash the ISO with existing tools (Rufus/Etcher/Ventoy/`dd`) and `omarchy-scan` can write the bundle to a directory or an existing `cidata` USB.
2. **[Major] Unaddressed Stage 5 Scope Cuts** (`Technical Plan §1–§3`, `Detailed Implementation Plan §4–§7, §10–§12`)
   * Over-scoped v1 adapters & pre-flight checks (`StuckRects3` binary parsing, 4 DEs, 4 terminals, 4 package managers, Wi-Fi conversion).
   * `vault://` templating engine instead of sealing sensitive AI config files directly inside `vault.age`.
   * Privilege boundary mismatch (`/var/lib/omarchy-setup/` root `0700` vs. systemd user unit vs. `/var/log/` vs. `pacman`).
   * `Open Questions` (lines 44–46) contradicting Go/adapter commitments in Detailed Implementation Plan.

---

### 2. Audit of Stage 6 & Stage 7 Additions Against `zoom-out-standard.md`

1. **[Blocker] Expanding Hybrid ISO Flashing Spec Instead of Cutting It** (Comprehension #3, Design Critic #6)
   * Documenting ISO acquisition, disk-wipe safeguards, and GPT/ISO9660 hybrid partitioning pulls the design deeper into an unnecessary subsystem. Cut hybrid ISO flashing from v1.
2. **[Major] Two-Pass Theme/Font Pipeline & `matugen`/`pywal` Dependency** (Comprehension #5, Design Critic #4)
   * Keep Phase A to a single offline pass: write `colors.toml` directly from extracted terminal colors (or fall back to a default Omarchy theme) using base-ISO fonts only.
3. **[Major] Specifying Wi-Fi Profile Extraction & Ordering Around It** (Design Critic #3)
   * Cut cross-OS Wi-Fi profile extraction/conversion; let the user connect to Wi-Fi once interactively in the Phase B terminal wizard.
4. **[Major] Specifying Phase B Auth Handling for HTTPS-Only Repos** (Comprehension #5)
   * Do not add credential-helper migration or interactive HTTPS auth plumbing in Phase B; warn during scan and skip/log non-SSH private repos.
5. **[Nit] Naming `secrets.json` Inside `vault.age`** (Comprehension #7)
   * Eliminated if sensitive AI config files are sealed directly inside `vault.age` instead of using `vault://` stripping.
6. **Acceptable Additions (No Bloat if Kept Minimal):**
   * `## Risks & Mitigations` (Design Critic #2, Structural #1).
   * Hyprland terminal launch for Phase B using existing Omarchy terminal/autostart (Comprehension #2, Design Critic #1).
   * Style/clarity edits and inline definitions (Comprehension #4, #6; Style #1–7).
