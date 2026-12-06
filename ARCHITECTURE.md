# Migration Toolkit Architecture

**Status:** Target architecture. The Phase 0 baseline, Phase 1 engine interfaces, and Phase 2 portable manifest contract are implemented; backup payload services, GUI, and multi-distro restoration remain planned.
**Source of truth:** The current implementation and [CODEBASE_AUDIT.md](CODEBASE_AUDIT.md). The system today is an Omarchy/Arch migration prototype with a Go scanner CLI, version-1 setup/style JSON, an optional age vault, a Linux-only Omarchy restore command and a Gunner integration. `web/` is a Next.js concept site, not an application UI.

## Goals and constraints

Build a local, offline-capable Windows-to-Linux migration toolkit that scans with clear uncertainty, lets users select data, produces a portable verifiable backup, prepares a target-specific plan, and restores only after review. Preserve the current CLI and bundle compatibility while evolving it. Keep the core independent of UI and distro. Never run imported scripts/configurations automatically. No automatic disk partitioning or destructive OS installation. No database, microservices or AI dependency in the migration path.

The initial data scope should be explicit: app inventory, selected developer tool/runtime facts, supported preferences/configs, user-selected ordinary files, and separately consented sensitive items. App compatibility is advisory. The product must show unsupported/omitted items rather than imply that a scan is complete.

## Architecture

```mermaid
flowchart TB
  UI[Wails + React/TypeScript] --> App[Application services]
  CLI[CLI commands] --> App
  App --> Engine[Migration engine]
  Engine --> Scan[Source scanner interfaces]
  Engine --> Plan[Compatibility planner]
  Engine --> Manifest[Manifest service]
  Engine --> Backup[Backup/payload service]
  Engine --> Restore[Restore orchestration]
  Scan --> Win[Windows scanners]
  Scan --> LinSrc[Linux inventory, if supported]
  Backup --> FS[Filesystem source and bundle store]
  Backup --> Vault[Optional encrypted sensitive payload]
  Restore --> Target[Target adapter interface]
  Target --> Omarchy[Omarchy / Arch]
  Target --> Ubuntu[Ubuntu]
  Target --> Fedora[Fedora]
```

### Layer ownership

| Layer | Owns | Must not own |
|---|---|---|
| Presentation (CLI, Wails UI) | Inputs, user review, rendering, progress display, cancellation request | Migration rules, package mapping, path validation, restore behavior |
| Application services | Use cases and boundary validation; coordinate scan/export/plan/restore | OS-specific probing, arbitrary shell execution, UI state |
| Core engine (`internal/engine`) | Use case orchestration, selection, planning, manifest lifecycle, progress and safe resume | Wails, terminal prompts, distro command strings, Windows registry APIs |
| Domain contracts (`internal/manifest`, app catalog) | Stable portable types, validation, IDs, compatibility evidence | Source-specific raw structures or package manager invocations |
| Source adapters | Windows platform inventory and file access; optional Linux source inventory | Target-side installation decisions |
| Payload services | Safe selection, streaming, hashes, encrypted sensitive payload separation, verification | App compatibility or distro policy |
| Target adapters | Capabilities, package/runtime/config actions, privilege and target policy | GUI presentation or manifest-authored commands |
| Integrations | Optional installer handoff such as Gunner/cidata | Core format ownership |

Keep adapter interfaces narrow and typed. Do not build a generic plugin framework until real third-party adapters are required. All external command use must go through a context-aware command runner with explicit executable, argument vector, timeout, cancellation, redaction and captured result; never use a shell for manifest values.

### Stable service surface

The initial public application service should support:

- `Scan(ctx, scanOptions) -> Inventory + Diagnostics`.
- `CreateSelection(inventory, userSelection) -> Selection` with validation and source fingerprints where practical.
- `Plan(ctx, manifest/inventory, targetID, choices) -> Plan + UnsupportedItems` without side effects.
- `Export(ctx, selection, destination, progress) -> VerifiedBundle`.
- `InspectBundle(ctx, path) -> Validation + integrity results`.
- `Restore(ctx, bundle, targetID, approvedPlan, progress) -> RestoreReport`.
- `Resume(ctx, operationID)` only when the recorded source/bundle digest matches the operation state.
- `Cancel(operationID)` as cooperative cancellation. A canceled write must leave no bundle that looks complete.

CLI and Wails call these services. UI does not compute checksums, map packages or directly access the registry/filesystem. Progress uses structured events with stable phase/item IDs, safe messages and totals where known; never send secret contents through UI events.

### Source scanner interfaces

Use capability-oriented typed interfaces, not a large all-or-nothing `Scanner` that every platform must implement. Initial capabilities: hardware inventory, installed-app inventory, developer tool inventory, supported configuration inventory, storage/filesystem facts, and file selection enumeration. Each result includes source ID, timestamp, confidence/provenance, status (`complete`, `partial`, `unavailable`, `not-scanned`), and diagnostics. Scanner failure for one category must not erase successful categories.

Windows implementation is primary. Keep registry, PowerShell, Store, WinGet, Scoop and WSL code under Windows source packages. Correct the current Linux storage probe before reusing its hardware representation. WSL should be a named source scope with its own status and home path, not a hidden extension to the Windows home scan.

### Target adapter interfaces

A target adapter reports identity/version, capabilities, available install routes, privilege requirements and offline/online requirements. It accepts a validated plan and returns structured per-action results. It does not accept arbitrary commands from JSON.

Initial adapters:

1. **Omarchy:** preserve existing theme, Arch mappings, verified Flathub, mise, SSH clone and vault behaviors behind adapter operations. Keep Gunner/cidata optional.
2. **Arch (generic):** defer until a distinct user story exists; do not label Omarchy operations “Arch” just because they call pacman.
3. **Ubuntu:** first non-Omarchy proof adapter; package/runtime and desktop policy explicitly tested on a declared supported release.
4. **Fedora:** follows the same adapter contract with dnf and Fedora-specific policy.

Ubuntu and Fedora should not inherit Omarchy defaults. Ubuntu and Debian may share low-level apt utilities later but have separate supported-release policy and adapter identity. Restoration supports no disk formatting, partition changes, or unattended OS installation.

### Backup and restore safety

The payload service uses an explicit user selection, an allowlisted policy for sensitive configuration, a staging directory, a manifest written last, per-file SHA-256, and a final verification pass before publication. Files are streamed; symlinks, reparse points, unsupported types, locked files and cloud-only placeholders follow an explicit policy and produce diagnostics. Destination files are never silently overwritten. Restore first inspects and verifies the entire bundle, produces a preview/plan and requires approval before changes. Use safe rooted path operations and no-follow semantics where supported. Do not execute shell/profile/editor config files. App settings are copied only where a typed, documented migrator exists.

Resumability uses an operation journal bound to a manifest/bundle digest and source selection. A partial output is not published as a valid bundle. Restore operations are idempotent where possible and report non-rollbackable actions. Existing Omarchy rollback remains limited to its current appearance scope unless expanded and tested explicitly.

### Compatibility and evolution

Keep current `omarchy-setup/` bundle v1 readable by the current Omarchy restore. Introduce the universal bundle in a separate namespace/format version; a compatibility adapter maps only fields that have an unambiguous equivalent. Do not change v1 meanings. The old CLI flags and behavior remain supported during transition; new `migrate` commands can be added alongside `omarchy-scan`. Deprecation requires a documented period and regression fixtures.

## Proposed repository layout

```text
scanner/                         # Go module initially, to avoid an immediate module move
  cmd/omarchy-scan/              # compatibility CLI
  cmd/migrate/                   # new universal CLI
  cmd/omarchy-auto-setup/        # compatibility entry point during extraction
  internal/engine/               # use cases and operation lifecycle
  internal/manifest/             # universal model, JSON and validation
  internal/selection/            # consent and file selection
  internal/payload/              # streaming, archive, digests, verification
  internal/compat/               # app identities, evidence, planner
  internal/source/windows/       # registry, Store, WSL, files, tools
  internal/source/linux/         # existing Linux inventory when useful
  internal/target/omarchy/       # existing behavior refactored behind contract
  internal/target/ubuntu/
  internal/target/fedora/
  internal/execx/                # context-aware command execution
  internal/progress/             # durable operation state
  internal/vault/                # separate sensitive data feature
schemas/                         # canonical JSON Schema and fixtures
integrations/omarchy-gunner/     # move only after compatibility path is planned
web/                             # marketing site remains independent
 desktop/                         # Wails app and React/TS UI, or scanner/desktop
```

Do not move existing directories as a first step. Add new packages, adapt existing code, then relocate only when import boundaries are proven and an explicit compatibility plan exists.

## Key decisions to settle before implementation

1. Supported Windows versions and whether WSL distribution contents count as separate selectable sources.
2. v1 file types, metadata preservation (timestamps, ACLs, alternate streams), maximum bundle size and removable media expectations.
3. Bundle layout: directory of content-addressed blobs versus archive. Favor streamed directory bundles initially if they fit cidata portability; avoid archive extraction risk. The choice must include atomic publication and verification semantics.
4. Secret categories and whether AI configs are sensitive by default. Keep secret payload encrypted separately from ordinary file payload.
5. Ubuntu/Fedora release matrix and package policy; package installation must be opt-in and must not imply package license transfer.
6. Wails app packaging/signing, update channel and whether the marketing Next.js app shares any components.
7. Module path migration. Defer until APIs are stable; module currently embeds Omarchy in its import path.
