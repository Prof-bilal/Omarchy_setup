# Partial-phase evidence ledger

This ledger records the current state of the phases that were previously partial. `Verified` means the acceptance scope has direct evidence; `Implemented / runtime pending` means the code and tests exist but the required native or VM gate has not run.

| Phase | Current status | Evidence | Remaining proof |
| --- | --- | --- | --- |
| 3 Windows scanners | Implemented / native gate pending | `go test ./...`; Windows parser tests; successful hosted Windows test run `47617491884` | Run the new native `--preflight` workflow step on Windows |
| 4 backup/verification/resume | Implemented / native filesystem breadth pending | Bundle, payload, selection, journal, corruption, resume, cloud-placeholder and conflict tests; Ubuntu QEMU file restore pass | Windows/NTFS and removable-filesystem runs |
| 7 restore orchestration | Verified locally | Full Go tests and vet; fake-adapter tests cover approval, plan digest, target identity, locks, retry, non-idempotent uncertainty and redaction | None for the platform-independent core |
| 8 Omarchy adapter | Implemented / universal ISO handoff pending | `omarchy-integration/test-cidata.sh` passes; real Omarchy 4.6 acceptance artifacts pass legacy installation, rollback, package/Flatpak restore and retry | Run `gunner-handoff.yml` and universal bundle through a real installed VM |
| 9 Ubuntu adapter | CLI verified / GUI pending | `/tmp/omarchy-restore-vm.f9GyYR/serial.log` proves real APT install, conflict preservation and idempotent retry | Run Fedora-style GUI acceptance once the desktop restore shell exists; Phase 5–6 GUI work is not implemented |
| 10 Fedora adapter | Implemented / VM and GUI pending | Fedora adapter tests, policy tests and `target-vm.yml` checksum-gated job | Run Fedora 44 DNF VM; then GUI acceptance once the desktop restore shell exists |
| 12 Windows dual-boot preflight | Implemented / native gate pending | Fixture tests cover all nine checks; catalog/mapping consistency test; EFI recovery docs; workflow gate added | Execute native Windows `--preflight` on hosted runner |
| 13 single-boot Gunner migration | Implemented / full E2E pending | Gunner config and staging safety tests; encrypted allowlisted `/etc` export; CIDATA stage/restore/retry smoke; real legacy Gunner installation artifacts | Universal `migration-bundle` export → Gunner wipe/install → first-login restore VM |
| 14 macOS source/distribution | Implemented / native macOS gate pending | Linux fixture tests; `CGO_ENABLED=0` amd64/arm64 cross-builds; macOS CIDATA workflow defined | Execute hosted Intel and Apple Silicon macOS jobs |

## Current local gates

From `scanner/`:

```sh
GOCACHE=/tmp/omarchy-go-build go test ./...
GOCACHE=/tmp/omarchy-go-build go vet ./...
```

Also verified: `git diff --check`, all workflow YAML parses, shell syntax checks, Ubuntu QEMU restore, and the pinned-Gunner CIDATA smoke test.

## Interpretation

The implementation is substantially complete for the nine partial phases, but the ledger intentionally does not mark native-platform, GUI, or full universal-install gates complete until their runtime output exists. Workflow definitions are not counted as passing evidence. Phases 5–6 remain outside the implemented scope and therefore prevent any claim that the entire 0–14 plan is complete.
