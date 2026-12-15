//go:build !windows

package wincred

import (
	"errors"

	"workflowstudio/internal/flow"
)

// Windows Credential Manager exists only on Windows.

func Read(flow.KeychainRef) (string, bool) { return "", false }

func Write(flow.KeychainRef, string) error {
	return errors.New("Windows Credential Manager is only on Windows")
}

func Delete(flow.KeychainRef) error {
	return errors.New("Windows Credential Manager is only on Windows")
}
