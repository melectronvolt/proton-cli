//go:build restricted

// Package buildmode selects the command and network policy at compile time.
package buildmode

// Restricted removes vault, raw API, administration and self-management access.
const Restricted = true
