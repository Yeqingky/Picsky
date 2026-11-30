//go:build !windows

package main

// trimWorkingSet 在非 Windows 平台不做任何事.
func trimWorkingSet() {}
