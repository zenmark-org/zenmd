// Package updates is how Zenmark updates itself (specs/app/updates). It checks a
// signed manifest on the GitHub release feed, downloads the DMG of a newer
// version, checks that the app inside is ours (signature, Team ID, bundle id,
// version, notarisation) and swaps it in when the app quits. The app's service
// (apps/zenmark/updates.go) and the command line (zenmd update) both call it.
//
// Everything that touches the network or runs a program is a variable or a
// parameter, so the tests use httptest and a fake command runner. The package
// imports nothing outside the standard library.
package updates
