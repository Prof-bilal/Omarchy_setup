# Stage 9: Implementation Readiness Test (`implementation_readiness_report.md`)

**Target:** `docs/designs/omarchy-auto-setup.md` (`DetailedRange: 172..214`, Pass 2)
**Verdict:** **FAIL** (5 Blockers in `DetailedRange` wiring/schemas; 0 Blockers in Codebase Details & Style).

---

## Implementation Readiness (`egm-implementation-readiness`) — FAIL

1. **[Blocker] Target Install Paths & Runtime Lookup** (Phase 3, lines 196–200): Specify target OS install paths for `omarchy-auto-setup` (`/usr/local/bin/omarchy-auto-setup`) and `mappings/` (`/usr/share/omarchy-setup/mappings/`), plus env override for `test_auto_setup.sh`.
2. **[Blocker] Undefined `state.json` Schema & `retry`/`status` Semantics** (Phase 3, lines 198–200): Define exact JSON keys, step IDs, status enum (`pending|completed|failed|skipped`), and resume behavior.
3. **[Blocker] Undefined Mapping Schemas & `//go:embed` Strategy** (`source_apps.json`, `apps.json`, `fonts.json`, lines 186, 196): Define schemas, core canonical IDs, unmapped-item handling, and `//go:embed` for `source_apps.json`.
4. **[Blocker] Missing Runtime Detection Mechanics** (Phase 2, lines 187–189 vs. line 178): Specify exact commands/files (`mise`, `.tool-versions`, `node -v`, `python3 --version`, `go version`, `rustup`) to populate `runtimes`.
5. **[Blocker] Unspecified Omarchy Target Interfaces** (Phase 3, lines 197–200): Specify `hyprland.conf` `source =` wiring, exact default terminal command, how active theme is read for `rollback_theme`, `colors.toml` keys, Waybar preset file/command, `monitors.conf` path, and `rollback-theme` scope.
6. **[Major]** `--non-interactive` passphrase flags (`--passphrase-env`/`--passphrase-file`), `--out` defaults, and overwrite behavior (lines 190–191).
7. **[Major]** Exact `ai_configs` archive-to-`$HOME` paths (`~/.claude.json` vs. `~/.claude/.claude.json`), skip-if-absent, and Windows/WSL2 collision rules (lines 190, 200).
8. **[Major]** `go.mod` module path + pinned versions, `//go:build` tags, and exact OS probe details (Windows light/dark mode, JSONC comments, WSL2 username, Linux GPU/DPI) (lines 180, 185, 187–189).
9. **[Major]** `<user>` resolution and `blkid`/`mount` handling in `cidata-setup-copy.sh` (line 197).
10. **[Major]** `target_rel_path` base (`$HOME`), `git clone` retry on existing dir, `nmcli`/`iwctl` flow, and `test_auto_setup.sh` stubbing for `sudo`/network/`age` (lines 200, 209).
11. **[Major]** Verification gates for Phases 3–5, and move `types_test.go` (or Phase 1 gate) so Phase 1 has tests (lines 181, 194–214).
12. **[Nit]** JSON Schema `$schema` draft + `additionalProperties` (lines 178–179); `#!/usr/bin/env bash` (not "POSIX `bash`") and `0600` on `vault.age` (lines 197–198).

---

## Codebase Details (`egm-codebase-details`) — 0 Blockers

1. **[Major]** Target OS paths (`cidata-setup-copy.sh` `<user>` resolution, `/usr/local/bin/`, Hyprland/Waybar/monitors paths) unspecified (lines 197–200).
2. **[Major]** Mapping schemas (`source_apps.json`, `apps.json`, `fonts.json`) and `//go:embed` / runtime lookup unspecified (lines 186, 191, 196, 199–200).
3. **[Major]** `--non-interactive` passphrase input and `state.json` schema unspecified (lines 191, 198, 200).
4. **[Major]** Missing verification gates for Phases 3 and 4 (lines 194–209).
5. **[Nit]** Add `./scanner/go.sum`, `//go:build windows` on `wsl.go`, `0600` on `vault.age`, `bash` vs. POSIX, and line 48 reference in `omarchy-auto-setup-research.md`.

---

## Style Reviewer (`egm-style`) — 0 Blockers

1. **[Nit]** "POSIX `bash` CLI" -> "`bash` CLI" (line 198).
2. **[Nit]** "mocked ... stubs" -> "`...` stubs" (line 209).
3. **[Nit]** "5 incremental phases" -> "5 phases" (line 174).
4. **[Nit]** Standardize grammatical voice across steps 1–15 (lines 178–214).
