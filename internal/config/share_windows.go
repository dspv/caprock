//go:build windows

package config

import (
	"errors"

	"golang.org/x/sys/windows"
)

// sharingBusy reports whether err is Windows refusing a delete or a rename
// because another handle has the file open. Go opens files without
// FILE_SHARE_DELETE, so a plain os.ReadFile in another goroutine or process
// (or an antivirus scan of a file just written) makes DeleteFile and
// MoveFileEx fail for as long as that handle lives. ERROR_ACCESS_DENIED is
// what MoveFileEx returns over a target held open, and what a name in the
// middle of being deleted returns.
func sharingBusy(err error) bool {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION) ||
		errors.Is(err, windows.ERROR_LOCK_VIOLATION) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
