# Stage 5: Initial Zoom Out Review (`zoom_out_report.md`)

**Target:** `docs/designs/omarchy-auto-setup.md` (Pass 2)

---

## Zoom-Out Architect (`egm-zoom-out`)

**Context Sufficiency:** Pass. **0 Blockers.**

1. **[Major] Two-Hop Package Mapping & Standalone JSON Schemas** (lines 97–103, 176–181, 186, 196): `canonical_apps` + separate JSON Schema files add indirection when v1 only targets Arch/Omarchy and `bash` does not validate JSON Schema at runtime. Consider collapsing `source_apps.json` + `apps.json` if multi-target support is not needed soon.
2. **[Major] Bare-Metal Firmware Checks & Broad Adapter Surface** (lines 28, 91–94, 185, 187–189): Firmware checks (`Confirm-SecureBootUEFI`, `lspci`) assume source hardware equals target hardware; narrowing adapters to highest-signal sources reduces parser surface area.
3. **[Major] Synthetic Theme Generation & `fonts.json`** (lines 26, 102, 108, 196, 199): Capturing `mode` (`dark | light`) + wallpaper and picking a built-in Omarchy theme avoids `color0..color15` scraping, `fonts.json`, and `rollback-theme`.
4. **[Major] `state.json` Checkpointing vs. Natural Idempotency** (lines 56–60, 113, 200): `pacman --needed`, `mise install`, and `git clone` skip-if-exists are naturally idempotent without mutating `state.json` in `bash`.
5. **[Nit] Altitude Drops** (lines 92–95, 108–113, 172–210): Move exact OS commands/regexes out of Technical Plan into implementation tasks.

---

## Inventive Catalyst (`egm-inventive-catalyst`)

**No false compromise detected.**
The architecture cleanly resolves source/target coupling (versioned IR), installer reliability vs. hydration (`archinstall` copy + first-login split), secret hygiene (`age -p` `vault.age` without `vault://` regex stripping), and failure recovery.
