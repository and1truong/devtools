//go:build e2e

package app

// Test builds only (docs/plan/04-security.md R8, R9): the automation plugin
// drives the app over the Unix socket that MYGO_AUTOMATION names.
// TestNoListenAutomationOnlyInE2E keeps it out of every other build.
import _ "github.com/egoist/mygo/plugins/automation"
