package core

import (
	"fmt"
	"os"
	"path/filepath"
)

// The machine policy (PolicyPath) can name trusted admin keys and pass
// secret variables to every tool, so it counts only when an administrator
// put it there. On Windows any standard user may create folders in
// C:\ProgramData and owns what they create: malware without admin rights,
// or another user of the same computer, could otherwise make its own key
// trusted "by policy" before IT deploys the real file.

// trustMachineFile checks that the file and its folder belong to an
// administrator and cannot be changed by others (replaced in tests).
var trustMachineFile = adminOwned

// readMachineFile reads a machine-wide file only when it is trusted.
func readMachineFile(p string) ([]byte, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	for _, q := range []string{p, filepath.Dir(p)} {
		if err := trustMachineFile(q); err != nil {
			return nil, fmt.Errorf("%s is not used: %v", p, err)
		}
	}
	return b, nil
}
