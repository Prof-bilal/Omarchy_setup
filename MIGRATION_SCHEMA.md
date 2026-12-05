# Portable Migration Manifest

**Status:** Proposed v1 contract. The existing `setup_profile.json`, `style_profile.json` and `app_plan.json` are separate version-1 Omarchy contracts; this design does not change their meaning. A compatibility reader maps only fields with a safe, unambiguous equivalent.

## Design goals

- Portable intent and inventory metadata, independent of Windows paths and Linux package names.
- Versioned JSON, strict validation, stable IDs and bounded input sizes.
- Payload references are separate from content; each file has size and SHA-256. Sensitive data is an encrypted payload with separate metadata and consent.
- The manifest records omissions and unsupported items so a successful export cannot imply full coverage.
- No executable commands, scripts, shell fragments or automatic config activation.
- Unknown fields policy is version-specific: v1 import rejects unknown fields in security-sensitive structures; future optional extensions use a namespaced extension object with limits.

## Bundle layout proposal

```text
migration-bundle/
  manifest.json                  # written last; bundle declares complete only after verification
  payload/sha256/<prefix>/<hash> # ordinary content, streamed and content-addressed
  sensitive.age                  # optional encrypted archive; not indexed by plaintext path/name
  operation.json                 # optional local resumability state; not part of portable identity
```

Do not use the current `omarchy-setup/` name for a universal bundle. Directory bundle is the initial proposal because it avoids broad archive extraction; it must still use atomic staging/publication and verify every object. Removable filesystem constraints, file count and CIDATA limits must be measured before freezing v1. `operation.json` contains no secret and cannot override the portable manifest.

## Manifest v1 example

```json
{
  "format": "org.omarchysetup.migration",
  "schema_version": 1,
  "bundle_id": "01JEXAMPLEULID",
  "created_at": "2026-12-05T12:00:00Z",
  "source": {
    "os": "windows",
    "os_version": "reported-version",
    "scanner_version": "0.2.0",
    "scopes": ["windows-user", "wsl:Ubuntu"]
  },
  "inventory": {
    "hardware": [{"kind": "gpu", "value": "NVIDIA Example", "confidence": "observed", "source": "windows-cim"}],
    "applications": [{"id": "app:obs-studio", "name": "OBS Studio", "publisher": "OBS Project", "source": "winget", "confidence": "exact-id"}],
    "developer_tools": [{"id": "runtime:go", "version": "1.25.0", "source": "executable"}],
    "repositories": [{"id": "repo:sha256-example", "remote": "https://example.invalid/org/project.git", "branch": "main", "dirty": false}]
  },
  "selection": {
    "files": [{"id": "file:01", "display_path": "Documents/notes.txt", "payload_id": "sha256:0123456789abcdef", "size": 42, "sha256": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "sensitivity": "ordinary"}],
    "settings": ["setting:terminal-profile"],
    "sensitive_payload": {"included": false}
  },
  "omissions": [{"category": "files", "source": "OneDrive/Documents/archive.zip", "reason": "cloud-placeholder-not-downloaded"}],
  "integrity": {"algorithm": "sha256", "manifest_digest": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", "payload_count": 1, "verified": true}
}
```

The example uses placeholder digests and versions; implementations must calculate them. `manifest_digest` is computed over canonicalized manifest content with the digest field omitted (define canonicalization before implementation). The sensitive payload must not expose cleartext names, original paths or content hashes that leak information; it should have encrypted internal metadata and a ciphertext digest/size in the manifest. Passphrases and keys are never serialized.

## Core fields and semantics

- `format` identifies this format family; `schema_version` is an integer major contract version.
- `bundle_id` is a random stable identifier, not a user/account identifier.
- `created_at` is RFC 3339 UTC. Scanner and adapter versions enable diagnosis.
- `source.scopes` names separately scanned locations such as Windows user and WSL distro. Avoid usernames, full hostnames and raw absolute paths by default.
- Inventory entries have stable domain IDs, source/provenance and confidence. Inventory is not a promise that the corresponding app/config can be installed.
- `selection` contains only user-approved items. A scan can discover without selecting. Sensitive selection is separate and defaults off.
- `payload_id` references a content-addressed blob. `display_path` is a sanitized relative path for user review; it is never used as an unchecked target path.
- File metadata policy v1 should preserve file bytes, relative path and modification time only if explicitly selected. Do not preserve Windows ACLs, alternate streams, reparse points or executable bits without a later schema/policy decision.
- `omissions` includes inaccessible, skipped, unsupported, too-large, changing, cloud-only and policy-excluded entries. Avoid recording secrets in paths/reasons.
- Integrity describes final verification. `verified=true` is only emitted after reading every payload back and checking length and digest.
- Target plan/results are target-specific records written in a separate plan/report file or later manifest extension. Source manifest remains immutable.

## Validation and safety

- Reject invalid format/version, duplicate IDs, malformed hashes, negative/over-limit sizes, duplicate target display paths under case-insensitive collision policy, absolute paths, drive/UNC prefixes, traversal, NUL/control characters, and unsupported path separators.
- Apply limits before allocation: manifest byte limit, entry count, path length, total bytes, individual file size, encrypted archive size, decompressed size and nesting depth.
- Store payload objects under generated digest paths, not user-supplied names. Verify digest at export and import; compare actual size. If identical bytes have same digest, de-duplicate.
- Restore maps a selected display path to a target path only after user review and target policy validation. Use rooted/no-follow filesystem operations and no-overwrite default. Conflicts require explicit user choice.
- Sensitive payload is encrypted separately with age using parameters selected and documented after performance testing. The manifest identifies ciphertext only; no plaintext key metadata.
- Do not deserialize executable formats into active settings or invoke any manifest content. JSON is data only.

## Compatibility and migration from existing bundle

1. Keep current v1 profile schemas and `omarchy-setup/` reader intact during transition.
2. Add a versioned legacy import adapter from the three profile files to the new manifest. Preserve app plan decisions and only import file references that can be safely represented.
3. Old CLI continues exporting old bundle format under existing flags by default until an explicit versioned CLI option or documented major release changes the default.
4. New universal CLI can produce the new format. Omarchy adapter supports both old v1 and universal format after fixture-based compatibility tests.
5. Never silently reinterpret old JSON fields. Legacy schema errors remain visible; unknown files are ignored only in the legacy behavior already documented and never copied wholesale.
6. Schema evolution: additive optional fields within v1 only if old readers can safely ignore them; security-sensitive consumers remain strict. Incompatible semantics require v2 and a migration function.

## Files that will eventually own this contract

- New Go model and validation under `scanner/internal/manifest/`.
- Canonical schema at `schemas/migration-manifest-v1.schema.json`.
- Golden valid/invalid fixtures under `testdata/manifest/v1/`.
- Existing `scanner/internal/profile/profile.go` and schemas remain legacy until compatibility tests pass; do not replace them in one step.
