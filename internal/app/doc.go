// Package app is the TUI core: it owns the single [Model] that holds all
// app state, the Bubble Tea event loop (Init / Update / View), and the
// View plugin registry.
//
// Visualization plugins register themselves into this package from their
// own init() via [RegisterView]; the active view is consulted through the
// [View] interface for cursor navigation, selection, and rendering. The
// rest of the package is wiring: keymap dispatch (update.go), screen
// composition (render.go), and external editor invocation (editor.go).
//
// Other packages call into app one of two ways: harnesses and the
// scanner feed data into the Model (Skills, Scopes), and views read
// model state via FilteredSkills / SelectedSkill / IsShadowed. The
// Model owns the cursor, the filters, the preview cache, and the op
// overlay; views are passive consumers.
package app
