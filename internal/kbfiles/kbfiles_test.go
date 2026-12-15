package kbfiles

import "testing"

func TestDecodeTextAndColumns(t *testing.T) {
	if s, ok := decodeText([]byte{0xEF, 0xBB, 0xBF, 'h', 'i'}); !ok || s != "hi" {
		t.Fatal(s, ok)
	}
	if _, ok := decodeText([]byte{'a', 0, 'b'}); ok {
		t.Fatal("zero bytes without a byte-order mark: binary")
	}
	if s, ok := decodeText([]byte{0xFE, 0xFF, 0, 'O', 0, 'K'}); !ok || s != "OK" {
		t.Fatal("UTF-16 big-endian", s, ok)
	}
	if colIndex("A1") != 0 || colIndex("C7") != 2 || colIndex("AA3") != 26 || colIndex("") != -1 {
		t.Fatal("columns")
	}
}
