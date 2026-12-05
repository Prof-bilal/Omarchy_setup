# Testing Strategy

This strategy covers the existing implementation and its planned evolution. The current repository has focused Go tests but no CI configuration was found. No tests were run while writing this strategy.

## Quality goals

1. Preserve existing `omarchy-scan`, v1 profiles/bundles and `omarchy-auto-setup` behavior while refactoring.
2. Detect incomplete scans and incomplete backups instead of reporting false success.
3. Reject malformed or hostile bundles before any target side effect.
4. Verify file payload bytes and metadata contract before publishing and before restoring.
5. Keep Linux distro policy and Windows APIs outside the portable engine.
6. Make retry/cancel behavior predictable after process interruption.
7. Ensure GUI is a thin client of Go services and does not leak secrets.

## Test layers

### 1. Unit and property tests

- Manifest parsing, version policy, strict unknown fields, canonical digest, stable IDs, duplicate entries and size/count limits.
- `profile.SafePath`, remote validation, schema parity and legacy conversion.
- App identity confidence/ambiguity, compatibility planning and deterministic ordering.
- Selection policy, sensitivity classification, path collision policy, exclusion and omission reporting.
- Payload streaming, SHA-256, content deduplication, atomic publish, no-overwrite restore and operation journal transitions.
- Target planning from capability facts without executing commands.
- Progress/cancel and digest-bound resume state.

Use table-driven tests and fuzzing for parsers, path/manifest inputs and archive readers. Fuzz limits must cap CPU and memory. Property tests should check that accepted restore paths remain beneath the destination root and that a digest mismatch is never considered verified.

### 2. Existing behavior regression tests

Keep current tests and add golden fixtures before extraction:

- `scanner/internal/scan/windows_apps_test.go`: WinGet source behavior, malformed and oversized files, absent `Sources`, unknown source.
- `scanner/internal/scan/terminal_test.go`: Windows Terminal JSONC parser and malformed values.
- `scanner/cmd/omarchy-scan/app_review_test.go`: interactive/noninteractive choices and unknown app preservation.
- `scanner/internal/profile/profile_test.go`: path/remote restrictions and schema behavior.
- `scanner/internal/vault/vault_test.go`: encrypted round trip, wrong passphrase, invalid archive path/type, Git include rejection and conflict preservation.
- `scanner/cmd/omarchy-auto-setup/*_test.go`: staging, rollback, retry, verified Flatpak and invalid bundle behavior.

Old output should be compared by semantic JSON and file inventory where timestamps/random encryption prevent byte-for-byte comparison.

### 3. Windows scanner tests

Use fixture-driven parsers and an injectable process/registry boundary. Native Windows CI is required for system APIs and path semantics.

Cases:
- Registry key absent, inaccessible, malformed output and command unavailable.
- Store/Scoop/WinGet duplicate identities and publisher/name collisions.
- PowerShell UTF-8/UTF-16, localized output, timeout, cancellation and partial JSON.
- WSL no install, multiple distros, default distro, stopped/locked distro, invalid home, Unicode names, inaccessible UNC path and `docker-desktop` exclusion.
- Hardware absent, integrated + discrete GPU, Secure Boot query unsupported and storage controller missing.
- Developer tool executable absent/version output malformed/config comments/aliases.
- Files: denied access, long paths, reparse points, junction loops, cloud-only placeholders, locked/changing file, alternate streams, case collision and Unicode normalization.

Every inventory field should retain source/provenance. Tests assert partial result diagnostics, not only successful values.

### 4. Backup and bundle security tests

- Traversal, absolute/drive/UNC names, NUL/control characters, duplicate and case-colliding paths.
- Symlink, hard link, reparse point, device, FIFO and unsupported file type policies.
- Huge manifest, entry count, file, total size, encrypted archive and decompression limits.
- Truncated/corrupted blob, incorrect size/hash, tampered manifest, ciphertext tampering and wrong passphrase.
- Source mutation during copy, source file disappearing, destination full, permission denied, process crash at every write/publish boundary, cancellation and resume.
- Existing destination and conflict behavior; never overwrite silently.
- Ensure manifest is published last and incomplete output is rejected by inspector.
- Confirm sensitive path/name/contents are not present in plaintext manifest, logs, progress events or error text.

### 5. Linux target adapter tests

Each adapter uses fake filesystem roots and a fake command runner for fast tests, plus disposable VMs for integration.

For Omarchy: mappings, theme files, rollback, package already present, declined full upgrade, verified Flathub subset, missing app route, mise failure/retry, SSH clone failure, and legacy v1 input.

For Ubuntu: supported/unsupported release, apt lock, package unavailable, offline, privilege denied, existing config conflict and retry.

For Fedora: supported/unsupported release, dnf absent/lock, stale metadata, no external repo enablement, privilege denied and retry.

Cross-adapter invariants: plan is side-effect free; every action is typed and user-approved; no shell string is formed from manifest content; no disk/partition command exists; unknown package is follow-up; state binds to manifest digest; failures are reported and safe to retry only when idempotent.

### 6. CLI and service contract tests

- Old flags, prompts, exit codes and bundle default remain stable.
- New CLI and GUI service use the same Go operations.
- Partial scan and diagnostics survive serialization.
- Command timeout, cancellation and redaction are enforced.
- `status`, `retry`, `rollback-theme` retain legacy behavior while new operation state uses versioned, digest-bound records.

### 7. GUI tests

- Component tests for all ten screens and all idle/loading/partial/error/canceled/success states.
- End-to-end keyboard-only scan to verified backup; screen reader labels/live status; visible focus; contrast and zoom.
- UI can only request typed actions; backend revalidates stale or manipulated inputs.
- Unknown compatibility never defaults to install or substitution.
- Sensitive content defaults off; passphrases do not enter logs, browser console, persisted state, telemetry or crash reports.
- Cancel and retry render accurate operation state and rollback limitations.

### 8. End-to-end and platform matrix

- Windows 10/11 versions selected for support, including at least one native Windows VM for registry, PowerShell and path behavior.
- WSL absent and present; at least one supported distro.
- Target VMs: declared Omarchy image/Gunner integration, supported Ubuntu release, supported Fedora release.
- Filesystems: NTFS source; Linux ext4 target; removable exFAT/FAT only if officially supported.
- Scenarios: clean migration, partial permissions, offline target, interrupted export, corrupt bundle, wrong vault passphrase, existing file conflicts, package failures, retry and fresh install/upgrade.
- The existing `omarchy-integration/test-cidata.sh` remains a focused staging smoke test, not a full integration substitute.

### 9. CI and release gates

- Go format, vet/static analysis, unit/fuzz seed corpus, schema parity and cross-compile checks.
- Native Windows job for Windows scanner tests; Linux jobs for core and adapter fakes; VM integration jobs scheduled or release-gated.
- Frontend lint/typecheck/unit/accessibility checks and Wails packaging smoke build on supported desktop systems.
- Dependency/license audit, SBOM, secret scanning, signed artifacts and manifest compatibility fixtures.
- Do not make Windows cross-compilation stand in for native behavior tests. Do not make a passing fake command test stand in for package-manager VM tests.

## Acceptance gate by release

### Initial engine/backup preview

No bundle reports verified unless every selected ordinary payload and optional encrypted payload passes integrity checks, manifest validation and completeness/omissions reporting.

### First desktop release

GUI and CLI share engine services; accessible scan/review/export journey; no destructive disk operations; old Omarchy CLI/bundles remain supported.

### First universal restore release

Omarchy plus at least Ubuntu and Fedora target integration suites pass on declared versions; restore begins only from verified bundle and approved plan; non-rollbackable steps are clearly reported.
