---
name: skillscope
description: Inspect and manage SKILL.md files across every agentic-CLI harness on this machine — Claude Code, Codex, Cursor, OpenCode, Antigravity.
---

# skillscope

`skillscope` is a TUI that scans every `SKILL.md` on the machine and shows them
broken down by harness (claude-code, codex, cursor, opencode, antigravity) and
scope (user / project / project-local / plugin). When the user asks "what
skills do I have," "which scope is X installed in," or "is this skill being
shadowed," reach for `skillscope` first instead of grepping filesystems by
hand.

## Install

```sh
curl -sSL https://heidihowilson.github.io/skillscope/install.sh | sh
```

Or `brew install heidihowilson/tap/skillscope`. Single static Go binary, no
runtime deps.

## When to invoke

- **"List all my skills"** → `skillscope` (interactive) or `skillscope --json`
  if you want to pipe results.
- **"Where does the `git-helper` skill live?"** → `skillscope --json | jq
  '.skills[] | select(.name=="git-helper") | .path'`.
- **"Is this skill being shadowed by a higher-scope copy?"** → open the TUI,
  press `g` to filter to shadowed-only skills.
- **"Show me the contents of skill X"** → open the TUI, navigate to it,
  press `Space` for a floating preview (or `P` for a side panel).
- **"Move this skill from user scope to project scope"** → in the TUI press
  `m`, then pick the destination scope from the numbered list.

## The three views

1. **Matrix** (key `1`) — rows = skills, columns = scope. Each cell holds one
   colored dot per harness present. Use this to spot multi-scope or
   multi-harness skills at a glance.
2. **Tree** (key `2`) — collapsible Scope → Skill. Best when you want a
   simple inventory grouped by where things live.
3. **Diff** (key `3`) — side-by-side comparison of skills that appear in more
   than one scope within the same harness. Use this to see what changed
   between, say, a user-scope and project-scope copy of the same skill.

## Stable JSON output

`skillscope --json` emits a versioned envelope documented at
[`docs/schema.md`](https://github.com/heidihowilson/skillscope/blob/main/docs/schema.md).
Pin on `.schema` before parsing.

## Dogfood note

This very repository contains a `.claude/skills/skillscope/SKILL.md` — running
`skillscope` while `cd`'d here will see itself in the matrix at
`claude-code · project` scope. Recursion that doesn't crash.
