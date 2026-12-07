//go:build !windows

package config

// sharingBusy is a Windows condition: POSIX deletes and renames a file another
// handle has open.
func sharingBusy(error) bool { return false }
