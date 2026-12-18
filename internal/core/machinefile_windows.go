//go:build windows

package core

import (
	"errors"

	"golang.org/x/sys/windows"
)

// adminOwned: p belongs to the Administrators group, SYSTEM or
// TrustedInstaller (what an installer or IT's tools leave), not to the
// user who happened to create it.
func adminOwned(p string) error {
	sd, err := windows.GetNamedSecurityInfo(p, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil {
		return errors.New("its owner cannot be read")
	}
	if owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) || owner.IsWellKnown(windows.WinLocalSystemSid) {
		return nil
	}
	if s := owner.String(); s == "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464" { // TrustedInstaller
		return nil
	}
	return errors.New("it does not belong to an administrator")
}
