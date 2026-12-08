# Partial-phase evidence ledger

This ledger records the current state of the phases that were previously partial. `Verified` means the acceptance scope has direct evidence; `Implemented / runtime pending` means the code and tests exist but the required native or VM gate has not run.

| Phase | Current status | Evidence | Remaining proof |
| --- | --- | --- | --- |
| 3 Windows scanners | Native tests and preflight passed | Windows test matrix and required native `--preflight` checks passed in runs `47974592711`, `47980120271`, `47980280945` and `47982591047` | No remaining Windows scanner gate in this phase |
| 4 backup/verification/resume | Implemented / native filesystem breadth pending | Bundle, payload, selection, journal, corruption, resume, cloud-placeholder and conflict tests; Ubuntu QEMU file restore pass | Windows/NTFS and removable-filesystem runs |
| 7 restore orchestration | Verified locally | Full Go tests and vet; fake-adapter tests cover approval, plan digest, target identity, locks, retry, non-idempotent uncertainty and redaction | None for the platform-independent core |
| 8 Omarchy adapter | Implemented / universal ISO handoff pending | `omarchy-integration/test-cidata.sh` passes; real Omarchy 4.6 acceptance artifacts pass legacy installation, rollback, package/Flatpak restore and retry | Run `gunner-handoff.yml` and universal bundle through a real installed VM |
| 9 Ubuntu adapter | Checksum-verified VM restore passed / desktop acceptance pending | Ubuntu 24.04 hosted VM jobs passed in runs `47974150774`, `47974826709`, `47975541806`, `47979152982`, `47980120415`, `47982590980` and `47986908919` | Exercise plan and restore through the native Linux desktop UI; run the new Windows-source bundle path |
| 10 Fedora adapter | VM restore passed / desktop acceptance pending | Fedora 44 VM jobs passed in runs `47907972449`, `47974150774`, `47974826709`, `47975541806`, `47979152982`, `47980120415`, `47982590980` and `47986908919`; adapter and policy tests pass locally | Exercise plan and restore through the native Linux desktop UI; run the new Windows-source bundle path |
| 12 Windows dual-boot preflight | Native hosted gate passed | Fixture tests cover all nine checks; catalog/mapping consistency test and EFI recovery docs; native `--preflight` passed in runs `47974592711`, `47980120271`, `47980280945` and `47982591047` | No remaining Windows preflight gate in this phase |
| 13 single-boot Gunner migration | Implemented / full E2E pending | Gunner config and staging safety tests; encrypted allowlisted `/etc` export; CIDATA stage/restore/retry smoke; real legacy Gunner installation artifacts | Universal `migration-bundle` export → Gunner wipe/install → first-login restore VM |
| 14 macOS source/distribution | Native source and desktop builds passed / signed distribution pending | Intel and Apple Silicon tests, native CIDATA export, and correctly tagged desktop builds passed in runs `47976805792`, `47980120271`, `47980280945` and `47982591047` | Signing, notarization and supported hardware acceptance remain release work |
| 11 Cross-platform end-to-end/release | Windows-source → Linux-target VM gate added / first run pending | The workflow exports a native Windows universal bundle, transfers the artifact, and passes it to Ubuntu/Fedora target VMs; previous separate Windows native and target VM jobs are green in `47986908867` and `47986908919` | Run the new cross-source workflow; prove the Omarchy/Gunner install path and signed/reproducible release artifacts |
| 5 Wails desktop shell | Native builds passed / packaging and screen-reader acceptance pending | Tagged Linux suite and current desktop app launch at 984×640 verified locally; native Linux, Windows, Intel macOS and Apple Silicon macOS desktop builds and hosted suites passed in runs `47980120271`, `47980280945`, `47982591047`, `47983638709` and `47986908867`. Typed Go-to-React method/event contracts are defined. Four Playwright checks cover all ten screens, focus/current-step announcements and restore journey | Installable packages and screen-reader acceptance |
| 6 Desktop migration workflow | Partial implementation / real-bridge E2E pending | App inclusion controls, Go-catalog route review with evidence date/source URLs and unknown-app visibility, root-bounded browser (symlinks/special files hidden), native file/folder pickers, policy-aligned size estimate with omissions, opt-in age-encrypted vault export, verified bundle, target plan, explicit approval, progress/cancel and durable restore state. Target vault importer verifies the bundle digest, requires separate approval/passphrase, rejects symlinked parents and preserves existing files. Go JSON contract test and Playwright regression checks cover progress, inventory DTO field names and sensitive-payload detection. Mock journey covers bundle inspection, Ubuntu plan, approved restore and separate vault import; it does not exercise the real Wails bridge or adapters | Complete developer inventory review and durable compatibility decisions; run real Windows-source → Linux-target desktop acceptance through the real bridge |

## Current local gates

From `scanner/`:

```sh
GOFLAGS='-tags=desktop,production,webkit2_41' GOCACHE=/tmp/omarchy-go-build go test ./...
GOFLAGS='-tags=desktop,production,webkit2_41' GOCACHE=/tmp/omarchy-go-build go vet ./...
```

Also verified locally: `npm ci`; `npm run build`; `npm audit` (zero vulnerabilities); four desktop Playwright UI checks; tagged `go test ./...` (117 tests across 24 packages); tagged `go vet ./...`; workflow YAML parsing; `git diff --check`. Hosted Ubuntu and Fedora restore tests passed in runs `47979152982`, `47980120415`, `47982590980` and `47986908919`; native desktop builds/tests, Windows preflight and macOS CIDATA export passed in runs `47980120271`, `47980280945`, `47982591047`, `47983638709` and `47986908867`.

## Interpretation

Workflow definitions and cross-compiles are not counted as native runtime evidence. Phases 5–6 still lack installable packages, screen-reader acceptance and real-bridge GUI end-to-end acceptance. The desktop Playwright journey uses mocked Wails bindings. Ubuntu and Fedora adapter VM proof is complete, but restore has not yet been driven through the desktop UI. Therefore the full 0–14 plan is not complete.
