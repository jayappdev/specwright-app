//go:build !windows

package core

import (
	"errors"
	"os"
	"syscall"
)

// adminOwned: p belongs to root and no one else may write to it.
func adminOwned(p string) error {
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("its owner cannot be read")
	}
	if st.Uid != 0 {
		return errors.New("it does not belong to an administrator (root)")
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return errors.New("others than its owner may change it")
	}
	return nil
}
