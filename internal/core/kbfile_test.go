package core

import "testing"

// A knowledge base's saved state comes from the project or a zip: a file
// name it holds must stay inside the project.
func TestReadKBFileStaysInside(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"../../.aws/credentials", "/etc/passwd", "a/../../x"} {
		if _, err := readKBFile(root, bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}
