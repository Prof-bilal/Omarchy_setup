# Partial-phase evidence ledger

This ledger records the current state of the phases that were previously partial. `Verified` means the acceptance scope has direct evidence; `Implemented / runtime pending` means the code and tests exist but the required native or VM gate has not run.

| Phase | Current status | Evidence | Remaining proof |
| --- | --- | --- | --- |
| 3 Windows scanners | Native tests and preflight passed | Windows test matrix and required native `--preflight` checks passed in run `47974592711` | No remaining Windows scanner gate in this phase |
| 4 backup/verification/resume | Implemented / native filesystem breadth pending | Bundle, payload, selection, journal, corruption, resume, cloud-placeholder and conflict tests; Ubuntu QEMU file restore pass | Windows/NTFS and removable-filesystem runs |
| 7 restore orchestration | Verified locally | Full Go tests and vet; fake-adapter tests cover approval, plan digest, target identity, locks, retry, non-idempotent uncertainty and redaction | None for the platform-independent core |
| 8 Omarchy adapter | Implemented / universal ISO handoff pending | `omarchy-integration/test-cidata.sh` passes; real Omarchy 4.6 acceptance artifacts pass legacy installation, rollback, package/Flatpak restore and retry | Run `gunner-handoff.yml` and universal bundle through a real installed VM |
| 9 Ubuntu adapter | Checksum-verified VM restore passed / desktop acceptance pending | Local result file `/tmp/omarchy-restore-vm.yKaKF3/results.raw` records `result=pass` and `native_test=pass`; Ubuntu 24.04 hosted job passed in run `47974150774` after explicit NoCloud selection | Exercise plan and restore through the native Linux desktop UI |
| 10 Fedora adapter | VM restore passed / desktop acceptance pending | Fedora 44 VM job passed in runs `47907972449` and `47974150774`; adapter and policy tests pass locally | Exercise plan and restore through the native Linux desktop UI |
| 12 Windows dual-boot preflight | Native hosted gate passed | Fixture tests cover all nine checks; catalog/mapping consistency test and EFI recovery docs; native `--preflight` passed in run `47974592711` | No remaining Windows preflight gate in this phase |
| 13 single-boot Gunner migration | Implemented / full E2E pending | Gunner config and staging safety tests; encrypted allowlisted `/etc` export; CIDATA stage/restore/retry smoke; real legacy Gunner installation artifacts | Universal `migration-bundle` export → Gunner wipe/install → first-login restore VM |
| 14 macOS source/distribution | Native macOS gates passed / signed distribution pending | Intel and Apple Silicon tests and native CIDATA export passed in run `47974592711`; Linux cross-builds also pass | Signing, notarization and supported hardware acceptance remain release work |
| 5 Wails desktop shell | Linux app launched locally / native matrix pending | `GOFLAGS='-tags=desktop,production,webkit2_41' go test ./...` passes 111 tests; tagged Linux binary builds and opens a 984×640 Wails window; tagged Windows x64 cross-build passes. Previous CI executables omitted Wails `desktop,production` tags and were stubs; corrected tag matrix is queued for the next hosted run | Confirm native Windows, Linux, Intel macOS and Apple Silicon artifacts; installable packages and keyboard/screen-reader acceptance remain |
| 6 Desktop migration workflow | Partial implementation / end-to-end acceptance pending | App inclusion controls, source-root-bounded native file picker and explicit paths, verified export, bundle inspection, target plan, explicit approval, progress/cancel events and engine-backed durable restore state; full Go suite passes | Add file tree/size estimate, full inventory and compatibility review, sensitive-data consent; run keyboard-only UI and Windows-source → Linux-target end-to-end acceptance |

## Current local gates

From `scanner/`:

```sh
GOFLAGS='-tags=desktop,production,webkit2_41' GOCACHE=/tmp/omarchy-go-build go test ./...
GOFLAGS='-tags=desktop,production,webkit2_41' GOCACHE=/tmp/omarchy-go-build go vet ./...
```

Also verified: `npm run build`; `npm audit` (zero vulnerabilities); `GOFLAGS='-tags=desktop,production,webkit2_41' go test ./...` (111 tests across 24 packages); tagged Linux desktop build and launch; tagged Windows amd64 cross-build; `go mod verify`; workflow YAML parsing; shell syntax and `git diff --check`. Hosted Ubuntu and Fedora restore tests passed in run `47974826709`; the final tagged desktop matrix is pending.

## Interpretation

Workflow definitions and cross-compiles are not counted as native runtime evidence. Phases 5–6 still lack installable packages, full design-spec coverage and GUI end-to-end acceptance; Ubuntu target VM proof also remains blocked by seed bootstrapping. Therefore the full 0–14 plan is not complete.
