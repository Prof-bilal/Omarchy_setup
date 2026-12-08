# Partial-phase evidence ledger

This ledger records the current state of the phases that were previously partial. `Verified` means the acceptance scope has direct evidence; `Implemented / runtime pending` means the code and tests exist but the required native or VM gate has not run.

| Phase | Current status | Evidence | Remaining proof |
| --- | --- | --- | --- |
| 3 Windows scanners | Implemented / native gate pending | `go test ./...`; Windows parser tests; successful hosted Windows test run `47617491884` | Run the new native `--preflight` workflow step on Windows |
| 4 backup/verification/resume | Implemented / native filesystem breadth pending | Bundle, payload, selection, journal, corruption, resume, cloud-placeholder and conflict tests; Ubuntu QEMU file restore pass | Windows/NTFS and removable-filesystem runs |
| 7 restore orchestration | Verified locally | Full Go tests and vet; fake-adapter tests cover approval, plan digest, target identity, locks, retry, non-idempotent uncertainty and redaction | None for the platform-independent core |
| 8 Omarchy adapter | Implemented / universal ISO handoff pending | `omarchy-integration/test-cidata.sh` passes; real Omarchy 4.6 acceptance artifacts pass legacy installation, rollback, package/Flatpak restore and retry | Run `gunner-handoff.yml` and universal bundle through a real installed VM |
| 9 Ubuntu adapter | Adapter implemented / latest VM job failed before test execution | Run `47907972449` reached the Ubuntu `login:` prompt after cloud-init did not run; no target restore result was written. Earlier local smoke evidence is retained at `/tmp/omarchy-restore-vm.f9GyYR/serial.log` | Fix NoCloud seed discovery and rerun the checksum-verified Ubuntu 24.04 VM gate |
| 10 Fedora adapter | VM restore passed / GUI acceptance pending | Fedora 44 matrix job passed in run `47907972449`; adapter and policy tests pass locally | Exercise plan and restore through the native Linux desktop UI |
| 12 Windows dual-boot preflight | Implemented / native gate pending | Fixture tests cover all nine checks; catalog/mapping consistency test; EFI recovery docs; workflow gate added | Execute native Windows `--preflight` on hosted runner |
| 13 single-boot Gunner migration | Implemented / full E2E pending | Gunner config and staging safety tests; encrypted allowlisted `/etc` export; CIDATA stage/restore/retry smoke; real legacy Gunner installation artifacts | Universal `migration-bundle` export → Gunner wipe/install → first-login restore VM |
| 14 macOS source/distribution | Implemented / native macOS gate pending | Linux fixture tests; `CGO_ENABLED=0` amd64/arm64 cross-builds; macOS CIDATA workflow defined | Execute hosted Intel and Apple Silicon macOS jobs |
| 5 Wails desktop shell | Implemented / packaging and runtime acceptance pending | Frontend production build; Linux native Wails build; Windows amd64 and macOS amd64/arm64 Go cross-builds; Go binding tests pass | Build and launch native artifacts on all three OSes; add installable packages and complete keyboard/screen-reader acceptance |
| 6 Desktop migration workflow | Partial implementation / end-to-end acceptance pending | App inclusion controls, explicit file-path selection, verified export, bundle inspection, target plan, explicit approval, progress/cancel events and engine-backed durable restore state; full Go suite passes | Add file tree/size estimate, full inventory and compatibility review, sensitive-data consent; run keyboard-only UI and Windows-source → Linux-target end-to-end acceptance |

## Current local gates

From `scanner/`:

```sh
GOCACHE=/tmp/omarchy-go-build go test ./...
GOCACHE=/tmp/omarchy-go-build go vet ./...
```

Also verified for the desktop changes: `npm run build`; `GOFLAGS='-tags=webkit2_41' go test ./...` (110 tests across 24 packages); matching `go vet ./...`; native Linux desktop build; Windows amd64 and macOS amd64/arm64 desktop cross-builds; `go mod verify`; workflow YAML parsing; shell syntax and `git diff --check`. The Ubuntu target VM rerun is currently failing before restore tests, as recorded above.

## Interpretation

Workflow definitions and cross-compiles are not counted as native runtime evidence. Phases 5–6 still lack installable packages, full design-spec coverage and GUI end-to-end acceptance; Ubuntu target VM proof also remains blocked by seed bootstrapping. Therefore the full 0–14 plan is not complete.
