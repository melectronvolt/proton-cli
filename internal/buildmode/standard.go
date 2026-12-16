//go:build !restricted

// Package buildmode selects the command and network policy at compile time.
package buildmode

// Restricted is off for the ordinary upstream build.
const Restricted = false
