# Partial-phase evidence ledger

This ledger records the current state of the phases that were previously partial. `Verified` means the acceptance scope has direct evidence; `Implemented / runtime pending` means the code and tests exist but the required native or VM gate has not run.

| Phase | Current status | Evidence | Remaining proof |
| --- | --- | --- | --- |
| 3 Windows scanners | Native tests and preflight passed | Windows test matrix and required native `--preflight` checks passed in runs `47974592711`, `47980120271`, `47980280945` and `47982591047` | No remaining Windows scanner gate in this phase |
| 4 backup/verification/resume | Implemented / native filesystem breadth pending | Bundle, payload, selection, journal, corruption, resume, cloud-placeholder and conflict tests; Ubuntu QEMU file restore pass | Windows/NTFS and removable-filesystem runs |
| 7 restore orchestration | Verified locally | Full Go tests and vet; fake-adapter tests cover approval, plan digest, target identity, locks, retry, non-idempotent uncertainty and redaction | None for the platform-independent core |
| 8 Omarchy adapter | Implemented / installed-VM acceptance pending | `omarchy-integration/test-cidata.sh` passed in run `48019665524`; it now creates a real universal bundle, verifies it, stages it through the pinned Gunner CIDATA loader, and dry-runs/restores/retries the selected file. Real Omarchy 4.6 acceptance artifacts pass legacy installation, rollback, package/Flatpak restore and retry | Run universal bundle through a real installed Omarchy/Gunner VM |
| 9 Ubuntu adapter | Checksum-verified VM restore passed | Ubuntu 24.04 VM jobs passed in runs `47974150774`, `47974826709`, `47975541806`, `47979152982`, `47980120415`, `47982590980`, `47986908919` and cross-source run `47991889345` | Add Linux/macOS source variants to the matrix and rerun after the CLI-only transition |
| 10 Fedora adapter | VM restore passed | Fedora 44 VM jobs passed in runs `47907972449`, `47974150774`, `47974826709`, `47975541806`, `47979152982`, `47980120415`, `47982590980`, `47986908919` and cross-source run `47991889345`; adapter and policy tests pass locally | Add Linux/macOS source variants to the matrix and rerun after the CLI-only transition |
| 12 Windows dual-boot preflight | Native hosted gate passed | Fixture tests cover all nine checks; catalog/mapping consistency test and EFI recovery docs; native `--preflight` passed in runs `47974592711`, `47980120271`, `47980280945` and `47982591047` | No remaining Windows preflight gate in this phase |
| 13 single-boot Gunner migration | Universal export and handoff smoke passed / install E2E pending | Gunner config and staging safety tests; encrypted allowlisted `/etc` export; run `48019665524` built and verified a real universal bundle, staged it through the pinned Gunner loader, then dry-ran, restored and retried it; real legacy Gunner installation artifacts | Universal `migration-bundle` export → disposable Gunner wipe/install → first-login restore VM |
| 14 macOS source/distribution | Native source and CLI builds passed / signed distribution pending | Intel and Apple Silicon source tests and native CIDATA export passed in runs `47976805792`, `47980120271`, `47980280945` and `47982591047` | Signing, notarization and supported hardware acceptance remain release work |
| 11 Cross-platform end-to-end/release | Windows-source → Ubuntu/Fedora target VM gate passed | Run `47991889345` exported a native Windows universal bundle and successfully restored it in both Ubuntu 24.04 and Fedora 44 guests; Go compatibility run `47991889312` passed on Windows and macOS runners | Rerun the expanded Windows/Linux/macOS source matrix through Ubuntu/Fedora VMs; prove the Omarchy/Gunner install path and signed/reproducible release artifacts |
| 5 Desktop shell | Removed from V1 scope | Wails/React app and frontend deleted; Wails Go dependencies and desktop CI jobs removed | Revisit only if CLI validation shows a desktop interface is needed |
| 6 Desktop migration workflow | CLI-first V1 | Existing `omarchy-scan` and `omarchy-auto-setup` commands remain; workflow is being expanded to export natively on Windows/Linux/macOS and restore in Ubuntu/Fedora QEMU guests | Rerun full matrix on CI; improve CLI prompts and user documentation from observed results |

## Current local gates

From `scanner/`:

```sh
GOCACHE=/tmp/omarchy-go-build go test ./...
GOCACHE=/tmp/omarchy-go-build go vet ./...
```

Historical checks included desktop frontend builds and mocked UI journeys; those are no longer V1 checks because the desktop app was removed. Hosted Ubuntu and Fedora restore tests passed in runs `47979152982`, `47980120415`, `47982590980`, `47986908919` and Windows-source cross-source run `47991889345`; native Windows/macOS CLI source gates passed in runs `47980120271`, `47980280945`, `47982591047` and `47991889312`. Current local verification is being rerun against the CLI-only tree.

## Interpretation

Workflow definitions and cross-compiles are not counted as runtime evidence. The desktop application was removed from V1 scope in favor of the CLI. Existing Windows-to-Ubuntu/Fedora VM evidence remains historical; the expanded native Windows/Linux/macOS CLI source matrix must run in CI before it is counted as complete. Therefore the full 0–14 plan is not complete.
