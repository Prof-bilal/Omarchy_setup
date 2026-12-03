# Consolidated Review Report (`consolidated_review_report.md` — Pass 2)

**Target:** `docs/designs/omarchy-auto-setup.md` (`FeatureRange: 1..171`, `DetailedRange: 172..214`)
**Overall Verdict:**
- **Feature Spec (`1..171`)**: **0 Blockers** (Structural: **PASS**, Inventive Catalyst: **No false compromise detected**).
- **Detailed Implementation Plan (`172..214`)**: **FAIL** on 5 wiring/schema Blockers that must be pinned down before coding.

---

## Prioritized Action Items

### 🔴 Blockers (Detailed Implementation Plan Wiring & Schemas)

1. **Specify Omarchy Target Install Paths & Runtime Lookup**: Define where `omarchy-auto-setup` (`/usr/local/bin/omarchy-auto-setup`), `apps.json`/`fonts.json` (`/usr/share/omarchy-setup/mappings/`), and `cidata-setup-copy.sh` are installed/invoked, plus an env override (e.g. `OMARCHY_SETUP_MAPPINGS_DIR`) for `test_auto_setup.sh`.
2. **Define `state.json` Schema & `retry`/`status` Semantics**: Pin down step keys, status enum (`pending|completed|failed|skipped`), and how `retry` resumes without re-running completed steps.
3. **Define Mapping Schemas (`source_apps.json`, `apps.json`, `fonts.json`) & `//go:embed`**: Specify JSON structures, initial canonical IDs, unmapped-item behavior, and `//go:embed` for `source_apps.json` in `omarchy-scan`.
4. **Specify Runtime Detection Mechanics**: Define exact commands/files (`mise`, `.tool-versions`, `node -v`, `python3 --version`, `go version`, `rustup`) for `windows.go`, `wsl.go`, and `linux.go` to populate `runtimes`.
5. **Pin Down Exact Omarchy Interfaces**: Specify `hyprland.conf` `source =` wiring, default terminal command (`xdg-terminal-exec` / `ghostty`), active theme read path for `rollback_theme`, `colors.toml` keys, Waybar `top`/`bottom` preset file/command, `~/.config/hypr/monitors.conf`, and `rollback-theme` scope (including monitor/Waybar restoration).

---

### 🟡 Majors (Feature Spec Hardening & Implementation Details)

6. **Safety & Portability Hardening**: Pre-validate `pacman -Si` before `pacman -S` (non-fatal per package); reject `..`/symlinks in `tar` extraction; strip Windows-only `.gitconfig` directives (`credential.helper = manager`, `core.autocrlf = true`); define Windows vs. WSL2 collision precedence; reconcile exact AI config allowlist (`~/.claude.json`, `~/.claude/settings.json`, `~/.cursor/mcp.json`, `~/.vibe/config.toml`).
7. **Clarify Phase A/B & CLI Details**: Clarify whether `exec-once` runs Phase A headlessly before opening the terminal for Phase B; define `--non-interactive` passphrase flags (`--passphrase-env`/`--passphrase-file`), `go.mod` module path + `go.sum`, `//go:build` tags, `<user>` resolution & `mount` in `cidata-setup-copy.sh`, and verification gates for Phases 3–5 (moving `types_test.go` to Phase 1 or updating Phase 1's gate).
8. **Calibrate Remaining Claims**: Baseline or remove `1–3 hours` (line 17), narrow `eliminates plaintext leak risk` (line 141), drop uncited `audited` on `age -p` (lines 153, 159), align `pre-migration theme rollback` terminology (line 31), and align `Hardware/Driver Mismatches` risk/mitigation (line 168).

---

### 🟢 Nits

9. Specify `0700` on `~/.ssh/` and `0600` on private keys/`vault.age`, `#!/usr/bin/env bash`, JSON Schema `$schema` draft, `wsl.go` `//go:build windows`, and Phase 5 `omarchy-auto-setup-research.md` line reference.
10. Tighten minor style items (CUJ 2 sentence split, `POSIX bash` -> `bash`, `mocked stubs` -> `stubs`, imperative voice in steps 1–15).

---

## Traceability Matrix

| Consolidated Item | Source Stage & Finding IDs |
| :--- | :--- |
| **#1 Target Install Paths** | Stage 6 #1, Stage 9 Impl #1, Stage 9 Codebase #1 |
| **#2 `state.json` Schema** | Stage 9 Impl #2, Stage 9 Codebase #3 |
| **#3 Mapping Schemas & `//go:embed`** | Stage 9 Impl #3, Stage 9 Codebase #2 |
| **#4 Runtime Detection** | Stage 6 #3, Stage 9 Impl #4 |
| **#5 Omarchy Interfaces & Rollback** | Stage 6 #2, Stage 7 Design #1/#2, Stage 9 Impl #5, Stage 9 Codebase #1 |
| **#6 Safety & Portability Hardening** | Stage 7 Design #3/#4/#5, Stage 9 Impl #7 |
| **#7 Phase A/B, CLI & Gates** | Stage 6 #4, Stage 9 Impl #6/#8/#9/#10/#11, Stage 9 Codebase #3/#4 |
| **#8 Claim Calibration** | Stage 7 Style #1/#2/#3/#4/#5 |
| **#9 Nits (Perms, Build Tags, Schemas)** | Stage 6 #5/#6/#7, Stage 9 Impl #12/#13, Stage 9 Codebase #5 |
| **#10 Style Polish** | Stage 7 Style #6–#11, Stage 9 Style #1–#4 |
