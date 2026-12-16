package fsutil

import (
	"errors"
	"syscall"
)

// errSharingViolation is ERROR_SHARING_VIOLATION: another handle has the
// file open without sharing delete. syscall names ERROR_ACCESS_DENIED,
// which a rename over an open file can give too, but not this one.
const errSharingViolation = syscall.Errno(32)

// busy: the rename failed because the file is open elsewhere for now.
func busy(err error) bool {
	return errors.Is(err, errSharingViolation) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}
