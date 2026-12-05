# Codebase Audit: Windows-to-Linux Migration Toolkit

**Inspection date:** 2026-12-05. **Scope:** Read-only code inspection; this document is the only file created. No build or tests were run. The working tree already contained uncommitted/untracked files; those were not changed.

## 1. Executive summary

This is an Omarchy-oriented migration prototype, not a universal Windows-to-Linux toolkit. It has real but limited Windows/Linux inventory, JSON setup/style profiles, an optional age-encrypted allowlisted credential/config vault, app decision review, and an Omarchy/Arch first-login restoration flow delivered through a patched Gunner ISO. It does **not** have a general Windows file backup engine, Wails desktop app, distro adapter framework, generic Linux restore, or a universal migration manifest.

The proposed Go engine + Windows scanner/backup + Linux restoration + Wails/React + distro adapters + JSON manifest is directionally appropriate. The engine must own portable planning, manifest validation, payload integrity, progress and retry state; source and target behavior belongs in adapters. The current Go commands directly own orchestration, and restore embeds Omarchy/Arch assumptions. `web/` is a Next.js marketing/concept page, not a desktop app.

Reusable foundations include strict profile validation, rooted/limited reads, app identity matching, Windows discovery, a narrow encrypted vault, repository/runtime/appearance detection, safe staging, retry state and focused tests. These need clear diagnostic reporting and a portable domain boundary before expansion.

## 2. Existing architecture

```mermaid
flowchart LR
  subgraph Source[Source machine]
    CLI[omarchy-scan CLI] --> Scan[internal/scan\nplatform build-tag detectors]
    Scan --> Apps[internal/apps\nembedded app catalog]
    CLI --> Profile[internal/profile\nsetup/style JSON]
    CLI --> Vault[internal/vault\nallowlisted age archive]
    CLI --> Bundle[omarchy-setup bundle]
  end
  Bundle --> Media[cidata]
  subgraph Target[Omarchy / Arch]
    ISO[Gunner patch + first-login hook] --> Stage[auto-setup stage]
    Stage --> Runner[Linux-only runner]
    Runner --> Omarchy[Omarchy appearance commands]
    Runner --> Arch[pacman + verified Flathub]
    Runner --> Runtimes[mise + Git clone + vault restore]
  end
  Web[web/: Next.js concept site] -. no runtime connection .-> CLI
```

`scanner/cmd/omarchy-scan` performs collection, prompts and export. `scanner/internal/scan` has shared scan logic plus build-tag-selected Windows/Linux implementations. `scanner/cmd/omarchy-auto-setup` is Linux-only and handles staging and restoration. The integration scripts patch a pinned Gunner checkout. There is one Go module (`scanner/go.mod`, module path includes `Omarchy_setup`, Go 1.25); there is no shared engine package or Wails binding.

## 3. Complete feature inventory

| Area | Implemented | Actual limit |
|---|---|---|
| Windows source | Registry uninstall apps, current-user Store apps, Scoop directories, Windows Terminal settings, WSL homes, GPU/DPI/theme, Secure Boot/storage hints | No general file backup; no WinGet export generation; partial inventory and command-output-based probes |
| Linux source | package names via pacman/apt/dnf/Flatpak; selected GNOME/KDE/Hyprland/Sway appearance; terminal/Waybar config; GPU/Secure Boot hints | Limited distro/desktop formats; package-manager outputs merged; storage probe has a likely bug |
| Developer setup | fixed canonical app set; Node/Python/Go/Rust version via mise files or executable | Fixed set and formats; no detector plugin/adapter API |
| Repositories | shallow walk of `Projects`, `code`, `work`; Git remote/branch/dirty/upstream checks | Records clone intent, not repository contents; Git auth material and other Git state are not migrated |
| App review | embedded catalog, aliases, alternatives, install/manual/keep-Windows/later/skip, essential flag | catalog and routes are Omarchy/Arch flavored; no distro-independent resolver |
| Configuration | wallpaper, mode, font/size, palette, bar position; selected AI config paths | limited files/formats; Omarchy target semantics |
| Bundle | `setup_profile.json`, `style_profile.json`, optional `app_plan.json`, wallpaper and `vault.age` | Split version-1 files; no unified manifest, payload index, checksums or backup verification |
| Secrets/config | age+scrypt archive for selected SSH, Git identity/default branch and allowlisted AI configs | narrow allowlist, not general app settings or files |
| Target restore | appearance, rollback-theme, app/package plan, mise runtimes, SSH Git clone, vault import, status/retry | Linux-only Omarchy/Arch; package actions may require full system upgrade |
| ISO integration | Gunner patch, build script, first-boot hook, cidata smoke script, Arch mappings | exact upstream commit and Omarchy version assumptions |
| Desktop UI | None | Next.js page is marketing/concept content only |
| CI/releases | No workflow found | no build/test matrix, package/signing/update path or release automation found |

## 4. Existing implementation analysis

### Repository, Go module and dependencies

- `scanner/`: only Go module, Go 1.25.0. Direct dependencies: `filippo.io/age v1.2.1` (vault encryption), `golang.org/x/term v0.21.0` (terminal/password handling). `golang.org/x/crypto` and `golang.org/x/sys` are marked indirect; Linux code imports `x/sys/unix` directly, so module metadata may need tidying.
- Go code uses standard library filesystem, JSON, archive, process and crypto APIs. Runtime commands include PowerShell, `reg`, `wsl.exe`, Git, `pacman`, `flatpak`, `mise`, `nmcli`, and Omarchy tools.
- `web/`: Next.js 16, React 19, TypeScript, Tailwind and ESLint. No Wails dependency or backend binding.
- `schemas/`: draft 2020-12 JSON Schema for setup/style/app plan. Go separately validates the same data; there is no parity test or generation.
- Tests cover profile validation, vault, Windows Terminal parsing, WinGet parsing, app decisions, staging, rollback, retry and Flatpak verification. They were not run. No CI config was found.

### CLI and export — `scanner/cmd/omarchy-scan/`

`main.go` defines output, prompt, vault and WinGet flags, calls `scan.Collect`, reviews Windows apps, writes validated JSON and optional payloads into a temporary directory, then publishes with a lock directory and rename. It can find a single `cidata` volume or accept a path. `app_review.go` handles explicit app choices and unknown detections.

**Reuse:** consent/review flow, staging pattern, passphrase prompt, app decision record. **Refactor:** extract a callable engine/export service and leave flags/TTY prompts as one front end; Wails cannot reuse this command-level flow directly. `cidata()` suppresses command errors; Linux parsing splits `lsblk` on a literal space, making unusual mount output fragile. No checksum/read-back verification is written.

### Shared scan — `scanner/internal/scan/scan.go`

Builds the profiles, recognizes a fixed set of app aliases, captures four runtimes, and walks three project roots to inspect Git status/remotes. It invokes host commands with `exec.Command`; the Windows path includes WSL-specific Git execution.

**Reuse:** source inventory concepts and repository parsing. **Refactor:** inject a command runner, add cancellation/timeouts/structured diagnostics, separate WSL into Windows adapter, and return inventory completeness. The fixed `knownApps` map is hardcoded. Package detections from several Linux managers are merged into one string map, losing package-manager provenance. `WalkDir` errors are ignored, so unreadable trees can look complete. Repo deduplication is heuristic. Runtime command order is map-derived.

### Windows scan — `platform_windows.go`, `windows_apps.go`

Uses registry commands for wallpaper/DPI/theme; reads Windows Terminal JSONC; calls WSL to enumerate distros and homes; runs a 30-second PowerShell script for installed/uninstall and Store apps; adds Scoop directory names; probes GPU, Secure Boot and storage hints. `ParseWinGet` limits input to 8 MiB and only consumes the WinGet source.

**Reuse:** initial Windows source adapter and app identity extraction. **Missing:** selected user files, Documents/Desktop/Pictures discovery, file copying, permissions/ACL policy, cloud placeholders, app-data/settings inventory, disk/capacity checks, metadata and completeness report. Most command errors become empty output; only app inventory produces a warning. No WinGet export is generated. WSL state/access failures are not summarized per distro. `ParseWinGet` trusts the parsed shape beyond requiring `Sources` to be non-nil.

### Linux scan and config parsing — `platform_linux.go`, `terminal.go`

Reads selected desktop settings and terminal files, Waybar position, GDK scale and GPU/Secure Boot hints; asks pacman, apt, dnf and Flatpak for installed names. `terminal.go` contains palette, JSONC, Windows Terminal and supported terminal parsers.

**Reuse:** selected parsers and profile mapping. **Limits:** small supported desktop/config set, simplistic theme inference and sparse diagnostics. The storage mode code searches the `lspci` output stored in a GPU variable for “raid”/“ahci”; this is not a reliable storage-controller probe. Direct `os.ReadFile` calls follow symlinks and do not impose size limits, unlike imported bundle reads; source files are local but should still have an explicit policy.

### App catalog/review — `internal/apps/`, catalog JSON, `app_review.go`

Catalog is embedded at build time. Matching uses app IDs or exact case-insensitive reviewed publisher/name pairs and rejects ambiguous identities. Labels strip control characters and are capped. Plans validate version, identities, choices and route syntax; tests exercise decision logic.

**Reuse:** identity matching, unknown classification and explicit user choice. **Refactor:** separate app identity/compatibility evidence from target package routes. `WindowsVM` is Omarchy-specific; route kinds are interpreted as Arch/Flathub/manual. Route syntax validation does not ensure a route exists; target rechecks and records follow-up. App routes exist both in embedded catalog and separate Arch mappings with no consistency check.

### Profiles and schemas — `internal/profile/profile.go`, `schemas/`

Defines setup/style structs and validators, safe relative paths, allowed Git remotes, bounded file reads through `os.Root`, strict JSON decode and atomic JSON writes. Profile fields include source OS, GPU/scale, canonical apps, runtime versions, Git remote/path/branch/auth type, selected AI configs and style.

**Reuse:** versioning, strict decode, path checks, size limits and rooted reads. **Refactor:** names/contracts (`omarchy-setup`, `Projects`, AI allowlist, bar position) are not universal. There is no generic payload index, hash, consent selection, provenance, unsupported item or target result. Go and JSON Schema validators are independent and observably differ: Go app token validation is lowercase-only while JSON Schema allows uppercase; no test ensures parity.

### Vault — `internal/vault/vault.go`

Collects allowlisted AI files and SSH key-shaped files, plus selected Git fields. Uses age scrypt encryption around gzip/tar; bounds file/archive sizes, rejects non-regular and unsafe paths, filters Git config and restores with exclusive create so conflicts are not overwritten.

**Reuse:** security policies for a separate credentials feature. **Limit:** not a file backup engine. Collection suppresses unreadable files and Git errors; duplicate relative files across multiple homes silently select the first. No completeness report, manifest binding, file digest or read-back verification. Passphrase loss is unrecoverable. Preserve the narrow scope unless separately designing/consenting to broader secret migration.

### Restore runner — `scanner/cmd/omarchy-auto-setup/`

Linux-only command accepts `stage`, phase A/B, `run`, `retry`, `status`, and theme rollback. It stages a whitelist, records status/logs under the user state directory, uses a lock and retries incomplete steps. Appearance writes Omarchy theme/shell/foot settings; online actions use Arch mappings/pacman, verified Flathub, mise and SSH Git clone. Vault import asks before activation and preserves conflicting files.

**Reuse:** validation, safe staging, progress/retry/idempotence patterns and conservative restore. **Refactor:** isolate in an Omarchy target adapter and extract engine planning/progress. Direct dependencies on `omarchy-theme-set`, shell commands, `/usr/share/omarchy-setup`, Arch repos, pacman and a full `pacman -Syu` prevent portability. Retry state is not bound to a manifest digest. State records do not provide transactionality across external side effects. Theme rollback does not undo packages/runtimes/repositories/secrets. Clone disables hooks during clone and uses no-replace publication, but the resulting project code is executable user content.

### ISO integration — `omarchy-integration/`

`build-iso.sh` requires a specific Gunner commit and adds binary/mappings, applies a patch and optionally builds. `gunner.patch` stages a validated bundle and creates the post-boot handoff. `post-boot` runs the setup phases; `test-cidata.sh` uses stubs to exercise bundle staging. Mappings are Arch packages/fonts.

**Reuse:** keep as optional Omarchy integration. It is coupled to pinned upstream files and Omarchy 4.6.0; the documented builder uses privileged Docker. The smoke script is not a full install/restore hardware test.

### Web/docs

`web/app/page.tsx`, `layout.tsx`, `globals.css`, `web/DESIGN.md` and `web/README.md` comprise a concept/marketing website. No actual scan UI, manifest editing, Wails bridge or Go calls exist. Root README documents the current Omarchy flow. Design/research/review Markdown documents describe intent, not implementation. No CI or release automation was found.

## 5. Reusable components

- `internal/profile`: validation, strict decoding, safe paths and bounded rooted reads.
- `platform_windows.go` and `windows_apps.go`: initial Windows inventory routines.
- `internal/apps`: identity matching, ambiguity rejection and choice model, with target routes separated later.
- `scan.go`: repository/runtime inventory as a source adapter capability.
- `internal/vault`: narrow optional credential/config encryption and no-overwrite restore.
- `terminal.go`: selected parsers and profile translation.
- auto-setup: retry/status patterns, conservative staging and conflict preservation.
- existing tests around vault safety, decisions, staging, rollback, retries and verified sources.
- `omarchy-integration`: retain as one optional target/integrator, not a shared engine dependency.

## 6. Components requiring refactoring

1. **CLI orchestration:** extract scan/review/manifest/export operations from `main`; CLI and desktop should call the same services.
2. **Scanner:** OS adapters, command abstraction, cancellation, timeouts, diagnostics and completeness; move WSL-specific logic to Windows.
3. **Profile contract:** portable manifest/payload models separate from target-specific appearance/setup settings; establish schema source of truth and compatibility policy.
4. **App catalog:** stable app identity/compatibility evidence separate from distro route mappings.
5. **Vault:** keep narrow, add explicit omissions and integrity/manifest association before expanding.
6. **Restore:** typed engine operations and target adapters, with Omarchy isolated; do not allow manifest-supplied arbitrary shell commands.
7. **Module/layout names:** decide product/module identity before public API adoption; current path embeds Omarchy.
8. **Web:** keep marketing site distinct or deliberately share components; add a real Wails app surface and stable bindings.

## 7. Missing components

- Selected-file discovery and backup/copy: exclusions, streaming, metadata policy, conflict handling, resume, interruption recovery and safe restore.
- Portable manifest with schema/version, source provenance, user selection/consent, payload size/hash, optional encrypted payload references, omissions, compatibility and target outcomes.
- Per-file and archive integrity verification, preflight/space check, dry run, preview, rollback policy and restore verification.
- Wails desktop UI with scan/review/consent, target selection, progress/cancel, secret handling, status and retry.
- Windows backup engine and richer inventory; generic Linux source/target detection.
- Target adapters for Arch, Omarchy, Ubuntu, Debian and Fedora; distro-specific privilege/package/runtime policy.
- Structured logging/redaction, deterministic command abstraction, cross-platform integration tests, CI, packaging/signing/update path, SBOM and universal-toolkit docs.
- Explicit support boundaries for app data, browser sessions, licensing, OneDrive/cloud files and unsupported items; these can be excluded initially but need clear policy.

## 8. Technical debt and security risks

### High priority

- There is no general backup or verification. Do not claim selected files migrate until payload completeness and hashes are proven.
- Preserve staging protections (`os.Root`, bounded reads, strict schemas, path/type allowlists) when adding payload handling. Never extract arbitrary paths, symlinks, devices or unbounded compressed data.
- Vault is opt-in and encrypted, but contains consequential SSH/AI data. GUI consent and logs must prevent secret disclosure. README notes installer credentials may share the cidata volume; communicate that boundary.
- Silent omissions in repository and vault scanning can make incomplete output look complete. Return structured omissions and ask informed consent before export.

### Other code-grounded findings

- Omarchy assumptions appear in module/profile names, app VM guidance, routes, restore commands, themes/state, Flathub remote and ISO patch.
- Shared scan logic contains WSL behavior, fixed app mappings and merged distro package output. Package mappings are duplicated between embedded catalog and external JSON.
- Optional command failures often appear as empty values without enough diagnostics.
- Linux storage detection searches GPU `lspci` output for controller text; likely incorrect.
- Go and JSON Schema validation drift; no parity test.
- No backup digest or read-back verification exists. Atomic rename helps publication but is not end-to-end media integrity/durability.
- Arch restore may perform a full system upgrade; this is a target-specific system action, not generic app installation.
- Resume state is not bound to the specific bundle digest, so replacing input during a partial run can make progress ambiguous.
- Go 1.25 and `os.Root` define a compatibility floor that should be made explicit and tested.

## 9. Architecture evaluation

The proposed architecture fits if shared Go means portable orchestration, manifest validation, payload integrity and state—not shared package manager or universal scanner. Windows and each Linux target have distinct inventory, metadata, permissions and privilege policies.

```text
React/TypeScript UI -> Wails bindings -> application services
                                      -> portable manifest/planner
                                      -> Windows/Linux source adapters
                                      -> payload store + optional secret vault
                                      -> Arch/Omarchy/Ubuntu/Debian/Fedora target adapters
```

- **Go:** good for cross-platform system tooling; expose typed API/events to CLI and Wails, independent of terminal prompts.
- **Windows scanner/backup:** current scanner is a start, not backup. Make file selection explicit, stream data, define metadata policy, and report access/cloud/lock omissions.
- **Linux restoration:** appropriate as adapters; current restore is specifically Omarchy/Arch.
- **Wails + React/TypeScript:** reasonable for local desktop app and Go-owned engine, but entirely new. Existing Next.js site does not become a Wails app by itself; keep marketing and desktop app separate unless sharing is justified.
- **Distro adapters:** necessary. Ubuntu/Debian can share apt mechanics but have separate policies; Fedora/dnf and Arch/pacman differ. Do not put package commands in manifest.
- **JSON:** suitable interchange format if versioned and strict. Include stable IDs, payload sizes/hashes, provenance, consent and unsupported items. Keep secrets out of cleartext manifest; reference encrypted entries.
- **Scope:** a first universal release should focus on selected files plus concise developer inventory and restore planning. Application compatibility/licensing/vendor installers are best-effort and often require user action.

## 10. Proposed repository structure

```text
cmd/migrate/                 # CLI transport
cmd/desktop/                 # Wails entry point
internal/engine/             # scan, plan, export, restore orchestration
internal/manifest/           # portable versioned types + validation
internal/payload/            # streaming files, hashes, archive integrity
internal/consent/            # selection and sensitive-data policy
internal/progress/           # cancellation and durable resumable state
internal/source/windows/     # registry, Store, WinGet, WSL, file selection
internal/source/linux/       # package/desktop/runtime inventory
internal/target/arch/
internal/target/omarchy/
internal/target/ubuntu/
internal/target/debian/
internal/target/fedora/
internal/appcatalog/         # app identity/evidence, no distro commands
desktop/frontend/            # React + TypeScript Wails UI
schemas/                     # canonical JSON Schema + compatibility fixtures
integrations/omarchy-gunner/ # optional pinned installer integration
docs/
testdata/                    # sanitized source and manifest fixtures
```

Keep UI and CLI thin. Adapter APIs should expose typed operations and structured outcomes, not execute commands supplied by the manifest.

## 11. Dependency recommendations

These are recommendations, not dependencies currently installed.

- Keep standard library for JSON/files/process/hash (`crypto/sha256`) unless a measured need justifies more. Existing `age` is suitable for opt-in secret payloads with documented parameters and format versioning.
- Select and pin a Wails version when implementing desktop; keep engine APIs independent so CLI/tests reuse them.
- React/TypeScript already exist under Next.js, but the current project is a site. Decide whether to share UI components or create `desktop/frontend`; avoid adding Next server/runtime without need.
- No additional hash dependency is needed. Specify archive format before selecting archive libraries; if using tar, enforce type/path/count/size/decompression limits and hostile-input tests.
- Choose a canonical schema source and add generation or parity validation; retain runtime Go validation.
- Avoid a general plugin framework until actual adapter needs require one.

## 12. Prioritized roadmap, dependencies and complexity

| Priority | Task | Dependency | Estimate* |
|---|---|---|---|
| P0 | Define v1 scope, manifest, threat/data model, support matrix and guarantees | None; gates the rest | M, 1–2 weeks |
| P0 | Extract engine APIs and typed diagnostics/cancellation; isolate Omarchy behavior | P0 contract | L, 2–4 weeks |
| P0 | Build selected-file payload store: streaming, exclusions, hashes, verification, conflict and resume policy | Manifest/security model | XL, 4–8 weeks |
| P0 | Windows source adapter with inventory completeness, file selection, metadata policy and native fixtures | Engine/payload interfaces | L–XL, 3–6 weeks |
| P1 | Port current behavior into Omarchy target adapter; define typed target capabilities | Engine APIs | M–L, 2–4 weeks |
| P1 | Validate manifest/schema compatibility, deterministic IDs and digest-bound resume state | Manifest design | M–L, 2–3 weeks |
| P1 | First non-Omarchy target (Ubuntu LTS or Debian based on audience) with dry-run and safe actions | Target API | L, 3–5 weeks |
| P1 | Wails shell and React/TS review, consent, progress, cancel and retry UX | Stable engine API | L–XL, 4–8 weeks |
| P1 | CI matrix, schema parity, Windows native and Linux adapter tests, static/security checks | Start alongside P0; release gate after adapters | M–L, 2–4 weeks |
| P2 | Fedora and remaining Arch adapter support; evidence-backed app mappings | Stable target API | M per adapter, 2–4 weeks |
| P2 | App-data/config migrators with conflict and rollback contract | Reliable payload foundation | L–XL per family |
| P2 | Signed packages, updates, SBOM, support diagnostics | Security/release model | L, 3–6 weeks |

*Assumes one experienced Go engineer plus design/QA support; scope and Windows metadata behavior can change estimates. S=days, M=1–2 weeks, L=several weeks, XL=multi-sprint.

## 13. Testing strategy

1. Unit tests for manifest validation/versioning, app identity, compatibility planning, safe paths, omissions, consent and conflict policy.
2. Schema contract tests against Go and JSON Schema, including old versions, unknown fields and compatibility fixtures.
3. Hostile payload tests: traversal, links/devices, malformed/truncated archives, huge counts/sizes, decompression limits, duplicate paths, digest mismatch, wrong passphrase and interrupted writes.
4. Windows adapter fixtures for PowerShell/registry/WinGet, Unicode/UTF-16, Store/Scoop, WSL inaccessible/multiple distros, permissions and command failures; mock runner tests for timeout/cancel.
5. Backup tests for large streaming, sparse/locked/cloud-placeholder behavior, symlink policy, source changes during copy, disk-full, resume, metadata policy and hash verification.
6. Target adapter fake commands/filesystems: exact planned operations, no implicit elevation, network policy, idempotency, no-overwrite, retries and rollback boundaries.
7. Native Windows CI and Linux target CI; compile all supported OS/architecture combinations. Cross-compilation alone cannot validate platform behavior.
8. End-to-end disposable Windows source and clean target VMs for each supported distro. Keep `test-cidata.sh` as an Omarchy integration smoke test, not the sole E2E test.
9. UI accessibility/keyboard, consent boundaries, progress/error/cancel/retry and log redaction; assert the UI does not duplicate engine policy.
10. Release checks for reproducible inputs, dependency/license/SBOM review, signing and manifest/state upgrade tests.

## 14. Final classifications

### KEEP

- Strict decoding, bounded rooted reads, safe path checks and atomic-write patterns in `internal/profile`.
- Narrow age vault and no-overwrite restore policy as a distinct credential/config feature.
- Windows app inventory and WinGet parser as initial source adapter.
- App identity/ambiguity handling, explicit user review and unknown status.
- Useful repo/runtime/appearance detectors and parsers, once moved behind adapters and made diagnostic.
- Existing tests for validation, vault safety, staging, decisions, retry, rollback and verified sources.
- Gunner/Omarchy integration as an optional target.

### REFACTOR

- `cmd/omarchy-scan`: separate terminal UX from engine services.
- `internal/scan`: split platform adapters from portable domain; report errors/completeness.
- `internal/profile` and `schemas`: establish portable manifest plus target-specific config and schema parity.
- `internal/apps` and mappings: identity/evidence separate from distro install routes.
- `internal/vault`: retain narrow scope; report omissions and bind integrity to manifest before expansion.
- `cmd/omarchy-auto-setup`: isolate as Omarchy adapter; extract typed operations/progress.
- Module naming, web/desktop boundary, command execution and hardware/storage detection.

### ADD

- Selected-file backup/restore, payload hashes, verification, resume and conflict policy.
- Portable versioned JSON manifest with provenance, consent, payload metadata, omissions and target results.
- Wails desktop UI and React/TypeScript migration workflow; current web page is not the GUI.
- Windows backup/richer inventory and generic Linux detection.
- Arch, Omarchy, Ubuntu, Debian and Fedora target adapters.
- Preflight, dry run, space/conflict review, cancellation, progress, digest-bound resume and restore verification.
- CI, cross-platform integration tests, schema checks, packaging/signing/release and universal-toolkit documentation.

---

**Not checked:** Builds/tests, live Windows/Linux behavior, external commands, and current upstream Gunner compatibility. **Risk:** This describes the inspected working tree; pre-existing uncommitted/untracked files may differ from the committed baseline.
