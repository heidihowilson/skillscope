// Package view is the umbrella for visualization plugins. The plugins
// themselves live in subpackages — matrix, tree, diff — each
// implementing [app.View] and registering itself via app.RegisterView
// from init(). This package has no Go source of its own; it exists as
// the natural import root for views and as a place to attach
// cross-view tests.
package view
