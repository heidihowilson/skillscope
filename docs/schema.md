# `skillscope --json` output schema

This file is the wire-format contract for the JSON emitted by
`skillscope --json`. The current version is **`v1`**.

## Contract rules

- The top-level value is always an **object** with a `schema` field.
  Consumers must read `schema` first and refuse to parse if it's a
  major version they don't understand.
- **Additive changes are backward-compatible.** Adding a new optional
  field, or a new harness id, does not change `schema`.
- **Breaking changes bump the major.** Renames, removals, type
  changes (e.g. `string → object`) require `v2`, etc.
- Consumers should ignore unknown keys.

## v1 envelope

```jsonc
{
  "schema": "v1",
  "generated_at": "2026-05-14T21:00:00Z",   // RFC 3339 UTC
  "harnesses": ["antigravity", "claude-code", "codex", "cursor", "opencode"],
  "skills": [ /* SkillRecord, see below */ ]
}
```

### Top-level fields

| field          | type     | notes                                                   |
| -------------- | -------- | ------------------------------------------------------- |
| `schema`       | string   | semantic version of this contract — always `"v1"` here. |
| `generated_at` | string   | RFC 3339 UTC timestamp of the scan.                     |
| `harnesses`    | string[] | ids of every harness compiled into the binary.          |
| `skills`       | object[] | one entry per `SKILL.md` found.                         |

### Skill record (`skills[i]`)

| field          | type    | notes                                                                |
| -------------- | ------- | -------------------------------------------------------------------- |
| `name`         | string  | skill name (frontmatter `name`, falling back to parent dir).         |
| `description`  | string  | frontmatter `description`, possibly empty.                           |
| `harness`      | string  | harness id (one of `harnesses`).                                     |
| `scope`        | string  | `"user"`, `"project"`, `"project-local"`, or `"plugin"`.              |
| `path`         | string  | absolute path to the `SKILL.md` file on disk.                        |
| `frontmatter`  | object  | full parsed YAML frontmatter. Omitted if absent.                     |
| `parse_error`  | string  | non-empty if the file couldn't be fully parsed. Omitted on success.  |

## Examples

```sh
# Get all claude-code skills:
skillscope --json | jq '.skills[] | select(.harness=="claude-code")'

# Refuse to parse newer schemas:
schema=$(skillscope --json | jq -r .schema)
[ "$schema" = "v1" ] || { echo "unsupported schema $schema"; exit 1; }
```
