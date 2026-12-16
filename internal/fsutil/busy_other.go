//go:build !windows

package fsutil

// busy: an open file never stops a rename here.
func busy(error) bool { return false }
