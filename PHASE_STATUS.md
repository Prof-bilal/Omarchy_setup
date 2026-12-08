# Partial-phase evidence ledger

This ledger records the current state of the phases that were previously partial. `Verified` means the acceptance scope has direct evidence; `Implemented / runtime pending` means the code and tests exist but the required native or VM gate has not run.

| Phase | Current status | Evidence | Remaining proof |
| --- | --- | --- | --- |
| 3 Windows scanners | Native tests and preflight passed | Windows test matrix and required native `--preflight` checks passed in runs `47974592711`, `47980120271`, `47980280945` and `47982591047` | No remaining Windows scanner gate in this phase |
| 4 backup/verification/resume | Implemented / native filesystem breadth pending | Bundle, payload, selection, journal, corruption, resume, cloud-placeholder and conflict tests; Ubuntu QEMU file restore pass | Windows/NTFS and removable-filesystem runs |
| 7 restore orchestration | Verified locally | Full Go tests and vet; fake-adapter tests cover approval, plan digest, target identity, locks, retry, non-idempotent uncertainty and redaction | None for the platform-independent core |
| 8 Omarchy adapter | Implemented / universal ISO handoff pending | `omarchy-integration/test-cidata.sh` passes; real Omarchy 4.6 acceptance artifacts pass legacy installation, rollback, package/Flatpak restore and retry | Run `gunner-handoff.yml` and universal bundle through a real installed VM |
| 9 Ubuntu adapter | Checksum-verified VM restore passed / desktop acceptance pending | Local result file `/tmp/omarchy-restore-vm.yKaKF3/results.raw` records `result=pass` and `native_test=pass`; Ubuntu 24.04 hosted VM jobs passed in runs `47974150774`, `47974826709`, `47975541806`, `47979152982`, `47980120415` and `47982590980` | Exercise plan and restore through the native Linux desktop UI |
| 10 Fedora adapter | VM restore passed / desktop acceptance pending | Fedora 44 VM jobs passed in runs `47907972449`, `47974150774`, `47974826709`, `47975541806`, `47979152982`, `47980120415` and `47982590980`; adapter and policy tests pass locally | Exercise plan and restore through the native Linux desktop UI |
| 12 Windows dual-boot preflight | Native hosted gate passed | Fixture tests cover all nine checks; catalog/mapping consistency test and EFI recovery docs; native `--preflight` passed in runs `47974592711`, `47980120271`, `47980280945` and `47982591047` | No remaining Windows preflight gate in this phase |
| 13 single-boot Gunner migration | Implemented / full E2E pending | Gunner config and staging safety tests; encrypted allowlisted `/etc` export; CIDATA stage/restore/retry smoke; real legacy Gunner installation artifacts | Universal `migration-bundle` export → Gunner wipe/install → first-login restore VM |
| 14 macOS source/distribution | Native source and desktop builds passed / signed distribution pending | Intel and Apple Silicon tests, native CIDATA export, and correctly tagged desktop builds passed in runs `47976805792`, `47980120271`, `47980280945` and `47982591047` | Signing, notarization and supported hardware acceptance remain release work |
| 5 Wails desktop shell | Native builds passed / packaging and accessibility pending | Tagged Linux suite (116 Go tests) and current desktop app launch at 984×640 verified locally; native Linux, Windows, Intel macOS and Apple Silicon macOS desktop builds and hosted test suites passed in runs `47980120271`, `47980280945` and `47982591047` | Installable packages and keyboard/screen-reader acceptance remain |
| 6 Desktop migration workflow | Partial implementation / end-to-end acceptance pending | App inclusion controls, Go-catalog route review with evidence date/source URLs and unknown-app visibility, root-bounded browser (symlinks/special files hidden), native file/folder pickers, policy-aligned size estimate with omissions, opt-in age-encrypted vault export, verified bundle, target plan, explicit approval, progress/cancel and durable restore state. Target vault importer verifies the bundle digest, requires separate approval/passphrase, rejects symlinked parents and preserves existing files; backend tests pass. A local Chromium smoke journey traversed export, regular restore and separate vault import using mocked Wails bindings; it does not exercise the real bridge or adapters. Hosted platform matrix passed in runs `47980120271`, `47980280945` and `47982591047` | Complete developer inventory review and durable compatibility decisions; run keyboard-only UI and real Windows-source → Linux-target desktop acceptance |

## Current local gates

From `scanner/`:

```sh
GOFLAGS='-tags=desktop,production,webkit2_41' GOCACHE=/tmp/omarchy-go-build go test ./...
GOFLAGS='-tags=desktop,production,webkit2_41' GOCACHE=/tmp/omarchy-go-build go vet ./...
```

Also verified: `npm run build`; `npm audit` (zero vulnerabilities); `GOFLAGS='-tags=desktop,production,webkit2_41' go test ./...` (116 tests across 24 packages); tagged Linux desktop build and launch; tagged Windows amd64 cross-build; `go mod verify`; workflow YAML parsing; shell syntax and `git diff --check`. Hosted Ubuntu and Fedora restore tests passed in runs `47979152982`, `47980120415` and `47982590980`; the native desktop matrix, native Windows preflight and native macOS CIDATA export passed in runs `47980120271`, `47980280945` and `47982591047`.

## Interpretation

Workflow definitions and cross-compiles are not counted as native runtime evidence. Phases 5–6 still lack installable packages, full design-spec coverage and GUI end-to-end acceptance. Ubuntu and Fedora adapter VM proof is complete, but restore has not yet been driven through the desktop UI. Therefore the full 0–14 plan is not complete.
