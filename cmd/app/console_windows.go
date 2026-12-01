//go:build windows

package main

import (
	"fmt"
	"log"
	"os"
	"syscall"
)

var (
	kernel32Console     = syscall.NewLazyDLL("kernel32.dll")
	attachConsoleProc   = kernel32Console.NewProc("AttachConsole")
	allocateConsoleProc = kernel32Console.NewProc("AllocConsole")
)

// attachForegroundConsole attaches to the parent console or creates one for a GUI-subsystem build.
func attachForegroundConsole() error {
	result, _, attachErr := attachConsoleProc.Call(^uintptr(0))
	if result == 0 {
		result, _, allocateErr := allocateConsoleProc.Call()
		if result == 0 {
			return fmt.Errorf("attach to parent console: %v; create console: %w", attachErr, allocateErr)
		}
	}

	stdout, err := os.OpenFile("CONOUT$", os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("open console output: %w", err)
	}
	stderr, err := os.OpenFile("CONOUT$", os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		_ = stdout.Close()
		return fmt.Errorf("open console error output: %w", err)
	}
	os.Stdout = stdout
	os.Stderr = stderr
	log.SetOutput(stderr)
	return nil
}
