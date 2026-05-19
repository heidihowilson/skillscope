package harness

import "github.com/charmbracelet/lipgloss"

// ScopeKind classifies where a skill scope lives.
type ScopeKind int

const (
	User ScopeKind = iota
	Project
	ProjectLocal
	Plugin
)

// String returns the lowercase label for a ScopeKind ("user", "project",
// "local", "plugin"); unknown values render as "unknown".
func (k ScopeKind) String() string {
	switch k {
	case User:
		return "user"
	case Project:
		return "project"
	case ProjectLocal:
		return "local"
	case Plugin:
		return "plugin"
	}
	return "unknown"
}

// Scope is a single root directory that may contain skills.
type Scope struct {
	Harness  string
	Kind     ScopeKind
	Path     string
	ReadOnly bool
}

// Context carries runtime info harnesses use to resolve scope paths.
type Context struct {
	CWD      string // current working directory
	RepoRoot string // empty when not inside a git repo
	HomeDir  string // os.UserHomeDir()
}

// Harness represents one agentic-CLI tool's skill conventions.
//
// Harness is part of skillscope's public plugin contract. New methods
// may be added in a minor version only when they can be safely
// defaulted via an embedded helper type; any signature change to an
// existing method is a major-version break. External harness
// implementations should treat this interface as stable across the
// 1.x line.
type Harness interface {
	ID() string
	Name() string
	Color() lipgloss.Color
	Scopes(ctx Context) []Scope
}

var registry []Harness

// Register adds a harness to the global registry. Call from init().
func Register(h Harness) {
	registry = append(registry, h)
}

// All returns registered harnesses in registration order.
func All() []Harness {
	return registry
}
