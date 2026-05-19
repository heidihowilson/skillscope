// Package diff is the [app.View] implementation for the diff view —
// when a skill name exists in more than one scope, render a side-by-side
// LCS-based line diff between the two SkillRecord bodies. Skill pairs
// with no peer fall back to a single-column rendering. Registers itself
// via app.RegisterView from init().
package diff
