//go:build js && wasm

package main

import "flag"

// profileFlags adds no flag to the demo: it has no disk to write the
// profiles to (see profile_native.go).
func profileFlags(*flag.FlagSet, *options) {}

// startProfiles has nothing to start in the demo.
func startProfiles(*options) (func() error, error) {
	return func() error { return nil }, nil
}
