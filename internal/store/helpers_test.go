package store

import "testing"

// openForTest opens a store that is closed when the test ends. Windows will
// not remove a database file that is still open, so a store left open
// fails the test when its temporary folder is cleaned up.
func openForTest(t *testing.T, dir string) (*Store, error) {
	t.Helper()
	s, err := Open(dir)
	if err == nil {
		t.Cleanup(func() { _ = s.Close() })
	}
	return s, err
}
