//go:build !windows

package main

// attachForegroundConsole is a no-op when the process already has standard streams.
func attachForegroundConsole() error { return nil }
