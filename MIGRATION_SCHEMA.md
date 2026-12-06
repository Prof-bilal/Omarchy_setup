# Portable Migration Manifest

**Status:** Implemented v1 contract. The existing `setup_profile.json`, `style_profile.json` and `app_plan.json` remain separate version-1 Omarchy contracts; this format does not change their meaning. The Go validator, JSON Schema, and checked-in fixtures define the v1 contract together.

## Design goals

- Portable intent and inventory metadata, independent of Windows paths and Linux package names.
- Versioned JSON, strict validation, stable IDs and bounded input sizes.
- Payload references are separate from content; each file has size and SHA-256. Sensitive data is an encrypted payload with separate metadata and consent.
- The manifest records omissions and unsupported items so a successful export cannot imply full coverage.
- No executable commands, scripts, shell fragments or automatic config activation.
- Unknown fields policy is version-specific: v1 import rejects unknown fields everywhere; future optional extensions require a namespaced extension object with limits.

## Bundle layout proposal

```text
migration-bundle/
  manifest.json                  # written last; bundle declares complete only after verification
  payload/sha256/<prefix>/<hash> # ordinary content, streamed and content-addressed
  sensitive.age                  # optional encrypted archive; not indexed by plaintext path/name
  operation.json                 # optional local resumability state; not part of portable identity
```

Do not use the current `omarchy-setup/` name for a universal bundle. A directory bundle is the initial proposal because it avoids broad archive extraction; it must still use atomic staging/publication and verify every object. Removable filesystem constraints and CIDATA limits remain Phase 4 packaging questions; they do not alter the frozen v1 metadata contract. `operation.json` contains no secret and cannot override the portable manifest.

## Manifest v1 example

The minimal complete example is [`basic.json`](testdata/manifest/v1/valid/basic.json). Bundle IDs are random UUIDv4 values. `manifest_digest` is SHA-256 over RFC 8785-style canonical JSON with `integrity.manifest_digest` omitted. Manifest object keys are fixed ASCII names, so canonical key order is lexical; strings use JSON canonical escaping, and numeric fields are integers only. Unknown fields, duplicate keys, non-UTF-8, trailing JSON, and nesting deeper than 64 are rejected. Changing canonicalization or field semantics requires a new schema version.

The v1 limits are 4 MiB per manifest, 10,000 items per inventory category and coverage records, 20,000 selected files and omissions, 4 TiB combined ordinary payload, 1 TiB per ordinary file, 64 GiB encrypted payload, 4,096 bytes per relative path, and 64 source scopes. Coverage must explicitly describe all seven categories: hardware, applications, developer tools, repositories, files, settings, and sensitive data. A repository's `dirty` field is omitted when unknown. Relative paths reject absolute, drive, UNC, traversal, control, backslash, and case-fold collisions. Go performs cross-field checks that JSON Schema cannot express portably, including reference resolution, global ID uniqueness, aggregate byte limits, payload counts, and digest verification; the fixture suite checks shared structural acceptance in both validators. Duplicate JSON object keys are rejected by the Go parser before schema validation; JSON Schema validates the parsed JSON data model and cannot distinguish duplicate source tokens.

Sensitive payload metadata is limited to `included`, the literal opaque ID `sensitive`, ciphertext size, and ciphertext SHA-256. It carries no original path, entry name, per-entry digest, passphrase, or key metadata. Omission records use a closed reason code and do not store source paths. Passphrases and keys are never serialized.

## Core fields and semantics

- `format` identifies this format family; `schema_version` is an integer major contract version.
- `bundle_id` is a random stable identifier, not a user/account identifier.
- `created_at` is RFC 3339 UTC. Scanner and adapter versions enable diagnosis.
- `source.scopes` names separately scanned locations such as Windows user and WSL distro. Avoid usernames, full hostnames and raw absolute paths by default.
- Inventory entries have stable domain IDs, source/provenance and confidence. Inventory is not a promise that the corresponding app/config can be installed.
- `coverage` gives complete/partial/unavailable/unknown status for every inventory and selection category, with a source and closed reason code. `unknown` is valid and avoids implying a complete scan when legacy data has no coverage report.
- IDs are namespaced (`app:`, `runtime:`, `repo:`, `setting:`, `file:`); repository IDs are SHA-256-derived from remote plus relative destination, while file IDs are opaque and never derived from the original path.
- `selection` contains only user-approved items. A scan can discover without selecting. Sensitive selection is separate and defaults off.
- `payload_id` references a content-addressed blob. `display_path` is a sanitized relative path for user review; it is never used as an unchecked target path.
- File metadata v1 preserves a user-selected file's bytes, relative path, size, and SHA-256. It does not preserve modification times, Windows ACLs, alternate streams, reparse points, or executable bits.
- `omissions` includes inaccessible, skipped, unsupported, too-large, changing, cloud-only and policy-excluded entries. Avoid recording secrets in paths/reasons.
- Integrity describes final verification. `verified=true` is only emitted after reading every payload back and checking length and digest.
- Target plan/results are target-specific records written in a separate plan/report file or later manifest extension. Source manifest remains immutable.

## Validation and safety

- Reject invalid format/version, duplicate JSON keys and IDs, malformed hashes, negative/over-limit sizes, duplicate target display paths under Unicode simple case-fold collision policy, absolute paths, drive/UNC prefixes, traversal, NUL/control characters, and unsupported path separators.
- Apply limits before allocation: manifest byte limit, entry count, path length, total bytes, individual file size, encrypted archive size, decompressed size and nesting depth.
- Store payload objects under generated digest paths, not user-supplied names. Verify digest at export and import; compare actual size. If identical bytes have same digest, de-duplicate.
- Restore maps a selected display path to a target path only after user review and target policy validation. Use rooted/no-follow filesystem operations and no-overwrite default. Conflicts require explicit user choice.
- Sensitive payload is encrypted separately with age using parameters selected and documented after performance testing. The manifest identifies ciphertext only; no plaintext key metadata.
- Do not deserialize executable formats into active settings or invoke any manifest content. JSON is data only.

## Compatibility and migration from existing bundle

1. Keep current v1 profile schemas and `omarchy-setup/` reader intact during transition.
2. Use the `manifest.FromLegacy` adapter to import safe values from the three legacy contracts. It preserves explicit app/runtime/repository selections, hashes repository identities, and reports Omarchy appearance, target-specific app routes, and absent encrypted content as omissions. It does not convert old wallpaper paths into portable files because the legacy profile alone does not contain the file bytes.
3. Old CLI continues exporting old bundle format under existing flags by default until an explicit versioned CLI option or documented major release changes the default.
4. New universal CLI can produce the new format. Omarchy adapter supports both old v1 and universal format after fixture-based compatibility tests.
5. Never silently reinterpret old JSON fields. Legacy schema errors remain visible; unknown files are ignored only in the legacy behavior already documented and never copied wholesale.
6. Schema evolution: additive optional fields within v1 only if old readers can safely ignore them; security-sensitive consumers remain strict. Incompatible semantics require v2 and a migration function.

## Files that will eventually own this contract

- Go model, bounded parser, digesting, validation, and lossy legacy conversion under `scanner/internal/manifest/`.
- Canonical schema at `schemas/migration-manifest-v1.schema.json`.
- Valid/invalid fixtures under `testdata/manifest/v1/`, checked against both the Go validator and JSON Schema.
- Existing `scanner/internal/profile/profile.go` and schemas remain legacy until compatibility tests pass; do not replace them in one step.
