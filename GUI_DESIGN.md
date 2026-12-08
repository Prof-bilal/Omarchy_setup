# Desktop GUI Design

**Status:** Specification for the separate Wails + React + TypeScript desktop application in `scanner/cmd/omarchy-desktop`; `web/` remains the independent Next.js concept site. The current desktop build connects scan, application inclusion, Go-catalog compatibility route review, a source-root-bounded folder browser and native file/folder pickers with policy-aligned size estimates, opt-in passphrase-encrypted vault export, verified bundle export, bundle inspection, target planning, approved target-side restore, and a separately approved no-overwrite Linux vault importer. Typed bridge DTOs and four Playwright checks cover Go JSON casing, progress, ten-screen keyboard traversal, and a mock restore plus vault import. Full inventory review, durable compatibility decisions, native packaging, screen-reader and real-bridge end-to-end acceptance remain open.

## Product principles

- User sees what was detected, what was not scanned, and what will be copied or changed.
- No migration begins without selection/review and an explicit final approval.
- Unknown app compatibility is clearly unknown; never silently substitute.
- Sensitive files have separate consent and encrypted handling.
- Backup verification finishes before the UI says the bundle is ready.
- No disk setup, partitioning or script/config execution.
- All screens support keyboard use, screen readers, visible focus and scalable text.

## Navigation and workflow

A guided flow has a persistent step list and Back/Continue controls. Scan may run first and save a local inventory draft. Users can return to prior review screens before export. Target selection can happen before or after the backup, but plan generation requires a selected target. The backup is portable and should not require an active target connection.

```mermaid
flowchart LR
  A[1 Welcome + scan] --> B[2 System overview]
  B --> C[3 Applications]
  C --> D[4 Developer tools]
  D --> E[5 Files + settings]
  E --> F[6 Linux distribution]
  F --> G[7 Compatibility + plan]
  G --> H[8 Backup + verify]
  H --> I[9 Progress]
  I --> J[10 Summary]
```

Global shell: product name/version, current step, scan/backup state, help link to local docs, and a privacy action that shows bundle path and selected categories. Do not show raw secrets in logs, summaries or tooltips.

## Screen specifications

### 1. Welcome and system scan

**Purpose:** Explain the workflow and start a read-only inventory scan. Show source OS/account and scan scope, including Windows and each detected WSL distro separately.

**Actions:** `Scan this PC`; `Choose scan categories`; `View privacy details`. Optional category selection: hardware, applications, developer tools, supported settings, WSL. No file copy starts here.

**States:** idle, scanning by category, partial result, canceled, failed. A missing PowerShell/permission must produce a category-level explanation and allow retry/continue with partial data.

**Engine calls:** `Scan`; consume structured progress and diagnostics. The UI does not shell out or parse command output.

### 2. Hardware and system overview

Show detected CPU/GPU/RAM/storage/display/firmware facts only when the source adapter supports them, with provenance and confidence. List unknown/unavailable fields explicitly. Present Secure Boot/storage compatibility as advisory checks, never promise Linux compatibility from a vendor name alone. This screen requires new hardware scanner capabilities; current code has GPU/display scale and coarse Secure Boot/storage hints only.

**Actions:** rescan category; mark a check for later; continue.

### 3. Installed application inventory

Searchable, filterable list with app name, detection source (registry/Store/Scoop/WinGet), publisher/ID, and confidence. Let users include/exclude inventory items from the migration plan. Distinguish duplicate records from distinct installations. Do not imply app binaries are backed up. Unknown entries remain visible and selectable for manual notes.

**Engine calls:** app inventory and `UpdateSelection`. Catalog matching is performed by Go; the UI renders match/confidence and choices.

### 4. Developer environment inventory

Sections for runtimes, editors/IDEs, CLI tools, package managers, Git repositories, WSL distro scopes and supported AI/dev configs. Show detected version, source path or command provenance, and whether the item is portable, installable, manual, sensitive or unsupported. Existing repo scan can inform clone intent, but repository files are not part of backup unless user selects them in the file step.

### 5. File and configuration selection

Tree/table picker for known user folders and supported config categories; user may add paths. Include size, item count, last modified summary, selection state and warning badges. Exclude OS/system directories by default; deny paths escaping allowed source roots; handle reparse points/symlinks explicitly. Sensitive categories (SSH, Git identity, AI config) have separate opt-in selection and encryption explanation. Show files inaccessible, changing, cloud-only or unsupported in an omission panel. Avoid uploading/browsing content; preview names and metadata only unless a future feature has a clear reason.

**Engine calls:** enumerate, estimate, validate selection. UI does not implement recursive file discovery or path security.

### 6. Linux distribution selection

Cards for supported target and version. Initial list: Omarchy/Arch, Ubuntu (declared LTS versions), Fedora (declared releases). Show adapter support level and requirements: online/offline actions, privilege prompts, available compatibility data. Unsupported distributions can be “not supported yet,” not inferred as compatible. Selecting target triggers a fresh target capability query when running on Linux; for a plan made on Windows, use adapter metadata bundled with the app and label its version.

### 7. Application compatibility and migration preview

For every selected app: same app, verified alternative, manual/vendor route, unsupported, or unknown. Display source/evidence date and confidence. Present the exact target package/source and any privilege/network action. Show total actions and unsupported items. User can keep item for manual handling, select a reviewed alternative, or omit it. The plan is deterministic and generated by Go.

**Actions:** `Recheck compatibility`, edit choice, export plan, continue. No installation occurs on this screen.

### 8. Backup and verification

Display destination picker, required/free space estimate, categories and sensitive-data status. Default to a new directory/volume location; no overwrite of existing bundle. If sensitive content is selected, collect passphrase in a protected field and ask confirmation; do not store it in frontend state longer than needed or in logs. Show copy and verify phases separately, including file count/bytes and omitted items. Completion requires digest verification and final bundle validation.

**Engine calls:** `Export`; render progress events. Cancel asks engine to stop safely; partial bundle is marked incomplete or removed, never recognized as valid.

### 9. Migration progress

This screen is for a target-side restore initiated from a verified bundle. Show preflight, current typed action, completed/skipped/failed/deferred counts, network/privilege waits, and durable operation ID. User may pause only where operation semantics allow; cancel must explain if a running package manager action cannot be interrupted safely. Retry failed/deferred actions after a new plan review. No “undo all” claim unless an adapter proves rollback.

**Engine calls:** `InspectBundle`, `Plan`, `Restore`, `Cancel`, `Resume`. Progress comes from Go; UI maps stable phase IDs to localized text.

### 10. Restoration summary

Report installed/migrated, already present, skipped, failed, deferred/manual, and unsupported items. Include bundle ID/digest, target adapter/version, timestamps, logs with secrets redacted, and safe next steps. Provide `Retry eligible actions`, `Open report`, `Show bundle location`. Explicitly list actions not rolled back or not safe to retry.

## Frontend/backend contract

Wails-bound methods should be coarse use cases (`StartScan`, `GetScan`, `SetSelection`, `BuildPlan`, `ExportBundle`, `InspectBundle`, `StartRestore`, `CancelOperation`, `GetOperation`). Never expose raw filesystem or process execution methods to JavaScript. Use generated TypeScript types from Go DTOs or contract fixtures; reject stale operation IDs and stale plan hashes. Backend revalidates every value received from UI.

## Visual system and accessibility

Use calm, high-contrast neutral surfaces with status conveyed by icon + text, not color alone. Table rows must be keyboard selectable; scanner state uses accessible live regions sparingly. Confirmation dialogs name the consequence and scope. Sensitive selection should use explicit consent text. All workflow states need empty/error/partial/loading designs. Keep the existing `web/DESIGN.md` as a visual reference only; do not assume its Next.js implementation is reusable without checking.

## GUI acceptance criteria

- All ten screens call Go service DTOs and contain no domain rules.
- UI handles partial scan, unknown compatibility, inaccessible files, failed/canceled export, invalid bundle, offline target and retryable restore.
- No secret bytes/passphrases are written to logs or progress events.
- Keyboard-only journey completes from scan through verified export and restore summary.
- The UI never advertises backup completion before backend integrity verification.
