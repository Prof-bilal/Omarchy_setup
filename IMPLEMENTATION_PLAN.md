# Implementation Plan: Universal Migration Toolkit

**Implementation authorized and underway.** Keep each phase open until its acceptance evidence is recorded. Estimates assume one experienced Go engineer with design/QA support. The plan preserves current users of `omarchy-scan`, the existing v1 JSON files, `omarchy-setup/` bundle, and `omarchy-auto-setup` while introducing a separate universal path.

## Delivery strategy

- Build beside existing code, then route old behavior through shared services only after parity tests.
- Do not move/rename directories or change module path in the first phases.
- Treat current Omarchy workflow as a compatibility target, not the universal engine model.
- Every phase produces a reviewable, working increment. Add tests along with nontrivial logic; do not defer all testing to the end.
- No database, microservices, AI service, disk installation or automatic execution of imported config/scripts.

## Dependency overview

```mermaid
flowchart TD
  P0[0 Preserve current behavior] --> P1[1 Stable engine interfaces]
  P1 --> P2[2 Portable manifest]
  P2 --> P3[3 Windows scanner adapter]
  P2 --> P4[4 Backup + verification]
  P1 --> P5[5 Wails shell]
  P3 --> P6[6 GUI scan/review connection]
  P4 --> P6
  P2 --> P7[7 Restore orchestration]
  P7 --> P8[8 Omarchy adapter]
  P7 --> P9[9 Ubuntu adapter]
  P7 --> P10[10 Fedora adapter]
  P6 --> P11[11 End-to-end integration + release]
  P8 --> P11
  P9 --> P11
  P10 --> P11
```

Phases 3 and 4 can proceed in parallel after phase 2. The GUI shell can begin after the service DTOs are agreed; real data connection follows the engine and backup APIs. Ubuntu and Fedora can proceed independently after the target contract, but Ubuntu is the first non-Omarchy proof.

## Phase 0 — Preserve existing behavior and establish a baseline

**Status:** Local baseline and compatibility work complete. The first hosted GitHub Actions run is pending a push or pull request.

**Objective:** Make the current CLI/bundle behavior an explicit compatibility contract before refactoring.

**Existing files to modify:** `scanner/cmd/omarchy-scan/*_test.go`, `scanner/cmd/omarchy-auto-setup/*_test.go`, `scanner/internal/profile/*_test.go`, `scanner/internal/vault/*_test.go`, root `README.md`, `.gitignore` only if new local build outputs require ignoring.

**New files:** `scanner/testdata/legacy-v1/` fixtures for setup/style/app plan and cidata bundles; CI workflow files under `.github/workflows/` after repo CI provider is chosen.

**Dependencies:** None. Confirm build environment and support platforms with project owner before enabling hosted runners.

**Acceptance criteria:** Document exact CLI flags, output files, status/retry/rollback behavior and limitations. Golden fixtures prove current v1 profiles remain readable and current CLI defaults are unchanged. Existing Omarchy integration remains optional and pinned.

**Test cases:** Windows/Linux compile matrix; valid and invalid legacy profiles; noninteractive export decision behavior; existing stage/vault/rollback/retry behavior; bundle conflict and output-exists cases. Run current tests to establish baseline when implementation begins.

**Risks:** Existing code is currently uncommitted in this working tree; the project must identify the intended source baseline before accepting changes. CI runners may not have Windows/Omarchy/Gunner hardware.

**Definition of done:** Baseline and compatibility fixtures are checked in; CI executes portable tests; compatibility contract is documented; no old behavior has been changed.

## Phase 1 — Extract stable engine and adapter interfaces

**Status:** Implemented and verified locally. The first hosted CI run is pending a push or pull request.

**Objective:** Move use-case orchestration behind Go services without changing observable CLI behavior. Establish typed diagnostics, progress and cancellation.

**Existing files to modify:** `scanner/cmd/omarchy-scan/main.go`, `scanner/internal/scan/*`, `scanner/internal/vault/vault.go`, and the compatibility entry point at `scanner/cmd/omarchy-auto-setup/main.go`. The previous auto-setup implementation and tests now live under `scanner/internal/target/omarchy/`.

**New files:** `scanner/internal/engine/` scan/export/restore services and DTOs; `scanner/internal/execx/` context-aware process runner; `scanner/internal/target/omarchy/` adapter and extracted implementation; unit tests beside each package.

**Dependencies:** Phase 0. No new third-party dependency required.

**Acceptance criteria:** CLI delegates to services and preserves flags, prompts, output bundle and exit semantics. Core packages have no imports from Wails, terminal UI, Windows-only packages or Omarchy command implementations. Scan returns category status/provenance/diagnostics. Operations accept context and emit structured progress. Every command is invoked with argument vectors, timeout and redaction policy.

**Test cases:** Fake scanner/adapter and fake command runner; partial scan; cancellation; timeout; nonzero exit; redacted arguments/output; deterministic output order; CLI golden output and bundle parity.

**Risks:** A large extraction could accidentally change ordering or interactive behavior. Keep changes narrow and route one use case at a time. Avoid an abstraction that merely wraps arbitrary shell commands.

**Definition of done:** Old CLI tests pass unchanged or have explicit expected-output updates; engine is callable without terminal; interfaces are documented and exercised with fakes.

**Implementation note:** Current scan/export DTOs still carry `profile.Setup`, `profile.Style` and `apps.Detected` for compatibility. Phase 2 added portable manifest types and a legacy conversion boundary; engine scan/export DTO integration is deferred until scanner and backup services adopt the new contract.

## Phase 2 — Define and implement portable manifest v1

**Status:** Implemented and locally verified. Hosted CI will run on the next push or pull request.

**Objective:** Introduce the universal JSON contract alongside legacy profile types and bind inventory/selection/payload metadata to a versioned bundle.

**Existing files to modify:** `scanner/internal/profile/profile.go` only for shared safe helpers or a legacy adapter; `schemas/setup_profile.schema.json`, `schemas/style_profile.schema.json`, `schemas/app_plan.schema.json` only to add parity tests/document legacy status; README docs for format selection.

**New files:** `scanner/internal/manifest/` types, bounded parser, validators, canonical digest rules and legacy conversion; `schemas/migration-manifest-v1.schema.json`; `testdata/manifest/v1/{valid,invalid}/`; `MIGRATION_SCHEMA.md` is the frozen design reference.

**Dependencies:** Phase 1 DTO decisions; agree on source scope, file metadata and bundle layout from `MIGRATION_SCHEMA.md`.

**Acceptance criteria:** Strict bounded parser; stable IDs; explicit provenance/confidence/completeness/omissions; explicit user selection; per-file size and SHA-256; sensitive payload is referenced without cleartext path/name/hash leakage; no executable field. Go validator and JSON Schema agree for all fixtures. Legacy conversion maps only unambiguous values and leaves old contract untouched.

**Test cases:** Valid/invalid fixtures; unknown fields; duplicate IDs and paths; malformed digest/size; traversal/drive/UNC/NUL; size/count limits; legacy v1 round trip or intentionally documented lossy conversion; canonical digest determinism.

**Risks:** The manifest package validates metadata and declared hashes but cannot verify payload bytes until Phase 4. The CLI still exports only the legacy bundle. Archive/removable-media constraints affect Phase 4 packaging, not v1 field semantics.

**Definition of done:** Schema is fixture-tested against both Go and JSON Schema; legacy compatibility conversion has explicit tests; manifest versioning and digest semantics are frozen. Met locally; hosted CI is pending.

## Phase 3 — Refactor Windows source scanners

**Objective:** Turn current build-tagged probes into modular Windows inventory capabilities with diagnostics, scope and testable command boundaries.

**Existing files to modify:** `scanner/internal/scan/platform_windows.go`, `scanner/internal/scan/windows_apps.go`, `scanner/internal/scan/scan.go`, `scanner/internal/scan/terminal.go`, corresponding tests and README support claims.

**New files:** `scanner/internal/source/windows/{hardware,applications,developer,storage,configuration,wsl}.go` as capabilities are implemented; fixture data under `scanner/testdata/windows/`; `*_windows_test.go` native tests and parser tests.

**Dependencies:** Phases 1–2; command runner and inventory DTOs.

**Acceptance criteria:** Existing registry/Store/Scoop/WinGet/WSL detections remain available. Each category reports complete/partial/unavailable and reason. Hardware probes distinguish unavailable from unknown; Linux storage bug is not propagated. WSL is an explicit separate scope. No source scanner writes or installs software. All external processes have bounded execution and cancellation.

**Test cases:** PowerShell JSON fixtures and failure cases; Unicode/UTF-16 WSL output; multiple/default/locked WSL distros; registry missing vs command failure; duplicate app records; malformed WinGet; denied access and timeout; hardware absent/unsupported.

**Risks:** Windows APIs vary by OS edition and account privileges. PowerShell command output is not a stable API; native Windows VM coverage is needed. Do not claim comprehensive application discovery based only on registry.

**Definition of done:** Scanner output is deterministic, diagnostics show partial coverage, native Windows CI passes, and legacy CLI output is maintained through an adapter.

## Phase 4 — Build selected backup, verification and resume services

**Objective:** Back up user-selected ordinary files safely and verify content before publishing a portable bundle; keep sensitive files separate.

**Existing files to modify:** `scanner/internal/profile/profile.go` only to reuse safe path/read patterns; `scanner/internal/vault/vault.go` only for a separate encrypted payload interface and omission reporting; `scanner/cmd/omarchy-scan/main.go` to call export service after parity is proven.

**New files:** `scanner/internal/selection/`; `scanner/internal/payload/` for streaming, blob store, SHA-256, verification and safe restore; `scanner/internal/bundle/` for staging/publish/inspect; operation journal package; tests and disk-failure fixtures.

**Dependencies:** Phases 1–2; Windows file enumeration from phase 3 can be stubbed initially. Final path, metadata and archive/directory layout policy approved.

**Acceptance criteria:** Selection is explicit; excluded categories are visible. File bytes are streamed, size/hash recorded and read back before final manifest publication. Failed/canceled export cannot appear valid. No overwrite by default. Symlinks/reparse points, cloud placeholders, inaccessible/changing files and unsupported metadata follow documented policies and are reported. Resume is bound to source selection and bundle digest. Sensitive content is opt-in, separately encrypted and not exposed in plaintext metadata.

**Test cases:** Large file without whole-file allocation; changing file during copy; source/destination permissions; no space/interrupted write; duplicate content; digest corruption; symlink/reparse point; path traversal; case collisions; cancel at each phase; existing destination; encrypted archive wrong passphrase and malformed content; incomplete journal cannot publish.

**Risks:** Filesystem behavior differs across Windows/NTFS, removable FAT/exFAT and Linux. Disk-full handling and atomic directory rename are filesystem-dependent. File locking/cloud provider semantics must be disclosed, not silently retried forever.

**Definition of done:** Verified bundle inspector can reject corruption; no destructive operation is required to create backup; omissions and verification result are visible; Windows and Linux filesystem tests pass.

## Phase 5 — Create Wails desktop shell

**Status:** Wails v2 + React shell and native Go bindings are implemented in `scanner/cmd/omarchy-desktop`; the correctly tagged app builds natively on Linux, Windows, Intel macOS and Apple Silicon macOS. Typed frontend method/event contracts and a Playwright keyboard test cover all ten screens with heading focus and current-step announcements; installable packaging and screen-reader acceptance remain pending. CI runs the desktop UI journey. CI uses the required `desktop,production` tags.

**Objective:** Build an installable desktop shell and typed Go-to-React boundary, initially with mock services.

**Existing files to modify:** `web/package.json`, `web/tsconfig.json`, `web/AGENTS.md`, `web/DESIGN.md` only if intentionally sharing code; otherwise leave marketing site independent. Root `.gitignore` for Wails outputs as required.

**New files:** `desktop/` Wails entry/config, React + TypeScript frontend, generated/contract DTOs, accessibility and UI tests, platform packaging config.

**Dependencies:** Phase 1 service DTO draft; choose Wails version, supported desktop OSes and signing strategy. No scanner/backup dependency for shell scaffolding.

**Acceptance criteria:** App launches on supported Windows and Linux dev environments; frontend invokes only typed application methods; mock service can drive scan, progress and errors; keyboard and screen-reader flow covers all ten screens at shell level. No migration business rules in TypeScript. Existing `web/` marketing page remains independently buildable.

**Test cases:** Component tests for all states, keyboard navigation, focus management, stale operation ID rejection, offline/empty/error state, no secret in browser console/logs, Wails build smoke test on selected platforms.

**Risks:** Wails platform packaging and WebView availability/signing differ. Avoid importing the whole Next.js server app into Wails. Generated type drift needs CI enforcement.

**Definition of done:** Wails shell builds in declared dev matrix; frontend has accessible screen skeletons and fake service tests; no real migration action is exposed prematurely.

## Phase 6 — Connect GUI to scan, review, plan and verified backup

**Status:** Scan, app/runtime/repository inclusion choices, a source-root-bounded file browser and native file/folder selection, policy-aligned file count/size estimates, opt-in encrypted sensitive vault export, bundle inspection, target-side planning, explicit restore approval, progress/cancel, shared durable restore state, and separately approved no-overwrite Linux vault import are connected. Go revalidates developer selections against a fresh scan. Five Playwright checks cover the mock workflow, keyboard navigation and explicit developer selections. A native Windows-source bundle passed Ubuntu 24.04 and Fedora 44 VM restore in run `47991889345`. Remaining work: compatibility decision UI and real-bridge desktop acceptance.

**Objective:** Deliver the first real desktop journey using the shared Go engine: scan Windows, review inventory/selections, choose destination, export and verify.

**Existing files to modify:** `scanner/cmd/omarchy-scan/` to call engine services; scanner source packages; possibly `web/DESIGN.md` only for shared visual references.

**New files:** GUI bindings/services for scan/selection/plan/export; screen components for requirements in `GUI_DESIGN.md`; end-to-end UI fixtures.

**Dependencies:** Phases 2–5 and Windows scanner/backup services (phases 3–4).

**Acceptance criteria:** Ten-screen flow can display partial scan, application/developer inventory, user-selected files/settings, target choice, compatibility preview and backup verification. Desktop and CLI use the same Go services. UI does not contain path/hash/package policy. Bundle can be inspected offline.

**Test cases:** UI-to-service contract tests; stale selection and changed source; partial scan; unknown apps; omitted files; sensitive-data default-off; cancellation; destination conflict; verified/corrupted bundle; keyboard full journey.

**Risks:** UI may imply data completeness beyond scanner coverage. Gate labels and completion status on backend diagnostics; keep unsupported items prominent.

**Definition of done:** User can scan and export a verified bundle using the desktop app and CLI; selected content is identical for equivalent input; all UI decisions are revalidated in Go.

## Phase 7 — Add platform-independent restore orchestration

**Objective:** Inspect bundle, resolve user choices and run safe typed operations through target adapter interfaces with durable, digest-bound state.

**Existing files to modify:** `scanner/cmd/omarchy-auto-setup/main.go`, `online.go`, `app_plan.go`, `appearance.go`, `internal/apps/`, `internal/profile/` as adapters are extracted.

**New files:** `scanner/internal/restore/` planner/orchestrator/state; `scanner/internal/target/` contracts/capability types; generic preflight/report; fake target tests.

**Dependencies:** Phases 1–2 and verified bundle from phase 4. GUI restore progress can remain mocked until adapter is ready.

**Acceptance criteria:** Core restore orchestration has no package-manager or Omarchy imports. It validates all input before side effects, creates dry-run plans, requires approval, records each typed action, supports safe retry, and binds operation state to bundle digest and target identity. No imported script/config auto-execution or destructive disk action.

**Test cases:** Invalid bundle rejected before side effects; plan determinism; adapter unavailable; offline; privilege denied; cancellation between actions; crash/restart; stale digest; already-completed idempotent action; conflict/no-overwrite; redacted report.

**Risks:** External package/config actions are not generally transactional. The engine must report rollback limits and not claim all-or-nothing restore. Ensure retry does not rerun unsafe non-idempotent action.

**Definition of done:** Fake adapters exercise orchestration; dry-run and report are stable; no existing restore behavior is removed before parity adapter lands.

## Phase 8 — Implement Omarchy adapter and compatibility path

**Objective:** Move existing working restore behavior behind the new contract while preserving old bundles and current commands.

**Existing files to modify:** `scanner/cmd/omarchy-auto-setup/*`, `omarchy-integration/*`, `scanner/internal/apps/catalog.json`, `omarchy-integration/mappings/*.json`, README and legacy fixtures.

**New files:** `scanner/internal/target/omarchy/`; `scanner/internal/legacy/omarchyv1/`; adapter integration fixtures and fake command tests.

**Dependencies:** Phase 7. Keep Gunner pinned integration as optional.

**Acceptance criteria:** Existing `omarchy-auto-setup` commands and v1 bundles continue to work. Omarchy adapter exposes capability and exact package/appearance actions; mappings are validated and single-sourced or consistency-tested. Full Arch upgrade remains an explicit adapter-specific approval with clear display. Theme rollback limits are documented. Universal bundle conversion is tested.

**Test cases:** Old profile/vault/app plan fixture; old CLI stage and first-login flow in fake environment; missing mapping; verified Flatpak; package already installed; declined upgrade; rollback; malicious/unknown route; state digest mismatch.

**Risks:** Gunner patch tracks upstream internals and may stop applying. Existing command success semantics must be preserved while internal packages change. Avoid making installer integration mandatory for ordinary restore.

**Definition of done:** Old test-cidata flow and CLI compatibility pass; new engine can plan and run equivalent Omarchy actions; adapter has no import path back into universal core.

## Phase 9 — Implement Ubuntu adapter

**Objective:** Prove migration is genuinely distro-independent with a non-Omarchy target.

**Existing files to modify:** `scanner/internal/scan/platform_linux.go` only for source-side package provenance if needed; app catalog only for evidence metadata; docs support matrix.

**New files:** `scanner/internal/target/ubuntu/`, versioned Ubuntu mappings/policies, VM integration tests and package fixtures.

**Dependencies:** Phase 7 contract; Phase 8 demonstrates adapter contract but need not block if independent.

**Acceptance criteria:** Declared Ubuntu versions supported. Adapter reports available capabilities and required privilege/network actions, provides dry-run, uses apt-native typed operations, never runs full system upgrade implicitly, preserves user data on conflict, and handles unavailable app mappings as manual follow-up.

**Test cases:** Supported/unsupported release, package exists/missing, package already installed, apt lock, no network, privilege denied, declined install, retry, config conflict, corrupted bundle.

**Risks:** Ubuntu package names, Snap/Flatpak policy, desktop environments and release support vary. Freeze a narrow release matrix before claims; never assume apt alone covers app availability.

**Definition of done:** Automated VM tests on supported release pass; GUI and CLI can produce and execute a reviewed Ubuntu plan; adapter-specific side effects are documented.

## Phase 10 — Implement Fedora adapter

**Objective:** Add Fedora under the same target operation model and validate the contract across a second non-Arch package ecosystem.

**Existing files to modify:** `scanner/internal/scan/platform_linux.go` only if shared inventory provenance needs adjustment; compatibility evidence/docs.

**New files:** `scanner/internal/target/fedora/`, Fedora mappings/policy, VM tests and package fixtures.

**Dependencies:** Phase 7; use Ubuntu findings to refine adapter contract before broad support.

**Acceptance criteria:** Declared Fedora releases have typed dnf actions, dry-run, privilege/network requirements, safe conflict behavior and no implicit broad upgrade. Unsupported alternatives remain manual/unknown.

**Test cases:** DNF unavailable, package unavailable, already installed, transaction lock, repository metadata stale/offline, privilege denied, retry and resume, file conflict, report redaction.

**Risks:** Fedora release cadence, third-party repositories, Flatpak and package naming differ. Keep supported versions explicit; do not silently enable external repositories.

**Definition of done:** Fedora VM suite passes; same manifest and core plan work without distro-specific UI branches; adapter policy is documented.

## Phase 11 — Cross-platform end-to-end, release and support readiness

**Status:** Hosted run `47991889345` exported a real universal bundle on a Windows runner, transferred it as a build artifact, then restored the selected file inside native Ubuntu 24.04 and Fedora 44 VMs. Omarchy/Gunner full-install proof and signed/reproducible distribution remain open.

**Objective:** Prove the complete Windows-to-supported-Linux journey, preserve old paths and prepare signed distribution.

**Existing files to modify:** root `README.md`, web marketing copy, `omarchy-integration/test-cidata.sh`, all relevant tests and CI configuration.

**New files:** E2E scripts/fixtures, supported-platform matrix, release workflow, SBOM/license artifacts, signing/package metadata, incident/support diagnostics documentation.

**Dependencies:** Phases 0–10; at least one Windows VM and disposable target VMs.

**Acceptance criteria:** Windows scan -> selection -> verified backup -> bundle transfer -> target plan -> approved restore -> summary works for Omarchy, Ubuntu and Fedora. Corrupt/partial backup is rejected before restore. Existing CLI and Omarchy v1 import remain supported. No disk operation or imported script execution occurs. Release artifacts are signed and reproducible to the stated level.

**Test cases:** Fresh install and upgrade, no-network, partial permissions, WSL present/absent, large backup, disk full, cancel/restart, tamper, wrong passphrase, target mismatch, package failures and manual recovery. Run UI accessibility checks and secrets/log redaction scan.

**Risks:** VM coverage cannot represent all hardware, filesystems, OEM Windows images or distro desktop customizations. Publish exact support matrix and known limitations; use staged releases.

**Definition of done:** Release gates pass; user docs explain scope, compatibility, verification and recovery; support report contains no secret content; approved support matrix is published.

## Phase 12 — Windows dual-boot hardening & pre-flight readiness

**Objective:** Add non-destructive Windows dual-boot readiness diagnostics, cloud-placeholder handling, and bootloader/UEFI recovery guidance before users boot the Omarchy ISO.

**Existing files to modify:** `scanner/internal/source/windows/hardware.go`, `scanner/internal/source/windows/storage.go`, `scanner/internal/source/windows/wsl.go`, `scanner/internal/apps/catalog.json`, `omarchy-integration/mappings/apps.json`.

**New files:** `scanner/internal/source/windows/preflight.go`, `scanner/internal/source/windows/preflight_test.go`.

**Dependencies:** Phases 2–4.

**Acceptance criteria:** Pre-flight probes detect BitLocker/Device Encryption, Fast Startup (`HiberbootEnabled`), UEFI vs. Legacy/MBR, Secure Boot state, EFI System Partition size (`< 300 MiB` warning), `Get-PartitionSupportedSize` shrinkable NTFS space, Intel VMD/RST (`iaStorVD`), and GPU/Wi-Fi PCI readiness. Cloud-only placeholders (`FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS`) are recorded in `manifest.Omissions`. App catalog is unified with `mappings/apps.json`, and `efibootmgr -v` snapshot recovery is documented.

**Test cases:** Fixture tests for BitLocker on/off, 100 MiB ESP warning, Intel VMD driver detection, Legacy/MBR blocker, and cloud-placeholder omission.

**Risks:** WMI/PowerShell permission differences across Windows 10/11 editions; handle partial probe failures with explicit `partial`/`unavailable` diagnostics.

**Definition of done:** All Windows pre-flight checks return structured pass/warn/blocker diagnostics with actionable remediation and pass unit tests.

## Phase 13 — Dual-boot to single-boot Omarchy migration & Gunner handoff

**Status:** Run `48019665524` passed on the pinned Gunner checkout. The handoff smoke now creates a real universal bundle, verifies and stages it through the CIDATA loader, then dry-runs, restores and retries its selected file. A disposable Gunner install VM is still required for end-to-end completion.

**Objective:** Enable users on an existing dual-boot Omarchy system to export their full setup, wipe internal drives cleanly via Gunner ISO, and auto-restore into a single-boot Omarchy install.

**Existing files to modify:** `scanner/internal/scan/platform_linux.go`, `scanner/internal/target/omarchy/`, `scanner/cmd/omarchy-scan/main.go`, `scanner/cmd/omarchy-auto-setup/main.go`, `omarchy-integration/gunner.patch`.

**New files:** `scanner/internal/source/linux/`, `scanner/internal/gunner/` (`user_configuration.json` generator + staging-drive safety checks), `scanner/internal/payload/` (streaming `/home` backup/restore with SHA-256 read-back verification).

**Dependencies:** Phases 2, 4, 8.

**Acceptance criteria:** `omarchy-scan --single-boot` (or `migrate single-boot`) exports `pacman -Qqen`/`pacman -Qqem`, Flatpaks, `mise` runtimes, Omarchy/Hyprland/Waybar/terminal configs, allowlisted `/etc` items (into `sensitive.age` only), verified `/home` payload, and single-disk `user_configuration.json` (`/dev/disk/by-id/...`, Btrfs + LUKS2 + Limine) to an external staging drive. Staging on the same physical disk as the wipe target is blocked. `omarchy-auto-setup` binds `state.json` to `manifest_digest` and restores packages and `/home` payload idempotently.

**Test cases:** Staging-disk-same-as-target rejection, 1.2× free-space check, FAT32 `> 4 GiB` file warning, SHA-256 read-back verification, and interrupted-restore resume.

**Risks:** Large `/home` directories exceeding FAT32 `cidata` limits; support secondary `exfat`/`ext4` `OMARCHY_DATA` payload partition when needed.

**Definition of done:** End-to-end export → Gunner single-boot install → first-login auto-restore completes in a VM without data loss or manual reconfiguration.

## Phase 14 — macOS (`darwin`) source support & cross-platform distribution

**Objective:** Add pure-Go (`CGO_ENABLED=0`) macOS environment migration (`internal/source/macos`) and hardware-aware dual-boot/compatibility diagnostics for Intel/T2 and Apple Silicon Macs.

**Existing files to modify:** `scanner/internal/scan/platform_linux.go` (add `//go:build linux`), `scanner/internal/profile/profile.go`, `scanner/internal/manifest/manifest.go`, `schemas/setup_profile.schema.json`, `schemas/migration-manifest-v1.schema.json`, `scanner/internal/apps/catalog.json`, `scanner/cmd/omarchy-scan/main.go`.

**New files:** `scanner/internal/scan/platform_darwin.go`, `scanner/internal/source/macos/` (`macos.go`, `hardware.go`, `applications.go`, `configuration.go`, `developer.go`, `plist.go`, `macos_test.go`), `scanner/cmd/omarchy-scan/cidata_darwin.go` (plus `cidata_windows.go`, `cidata_linux.go`).

**Dependencies:** Phases 1–2.

**Acceptance criteria:** `CGO_ENABLED=0 GOOS=darwin GOARCH=amd64` and `GOARCH=arm64` build cleanly from Linux CI. Schema and validators accept `"darwin"`. `cidata` auto-detection works via `diskutil list -plist` and `/Volumes/CIDATA`. Scanner inventories Homebrew (`brew:`/`cask:`), `.app` `Info.plist` (`bundle:`), `mas`, appearance/wallpapers (`Index.plist`/`desktoppicture.db` without triggering `osascript` TCC prompts), iTerm2/Terminal.app/Ghostty, and runtimes—without dumping macOS Keychain. Hardware diagnostics distinguish Intel/T2 (`linux-t2`, Startup Security, APFS resize, FileVault) from Apple Silicon (`arm64` non-bootable on `x86_64` ISO).

**Test cases:** Mock `execx.Runner` unit tests for `plutil`, `brew info --json=v2`, `diskutil`, `system_profiler`, and `fdesetup` runnable on Linux CI; schema validation for `"darwin"` manifests.

**Risks:** Gatekeeper quarantine on unsigned downloads and macOS TCC prompts; mitigate via Homebrew Tap distribution and Apple Developer ID signing/notarization.

**Definition of done:** `omarchy-scan` runs on macOS (Intel & Apple Silicon), exports a valid bundle to `/Volumes/CIDATA`, and passes all CI unit tests.

## Cross-phase dependency and delivery notes

- Phases 3 and 4 are parallelizable after schema decisions; phase 5 can build mock UI concurrently after service DTO freeze.
- Phases 8–10 depend on stable restore contract; Ubuntu then Fedora is recommended so at least two package ecosystems exercise it.
- Phase 6 should not promise restore until phases 7–10 land; early GUI release can support verified backup and preview only.
- Complexity: phases 0–2 M/L, phases 3–4 L/XL, phases 5–6 L/XL, phase 7 L, each target adapter M/L, phase 11 L/XL.
- Timeline should be estimated from a staffed project after phase 0. A solo engineer should expect several months, not a short rewrite; test infrastructure and Windows VM access are critical path dependencies.
