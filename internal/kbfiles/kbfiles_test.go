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

func TestWordTables(t *testing.T) {
	doc := `<w:document xmlns:w="w"><w:body>` +
		`<w:p><w:r><w:t>Prices</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Item</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Price</w:t></w:r></w:p></w:tc></w:tr>` +
		`<w:tr><w:tc><w:p><w:r><w:t>Tea</w:t></w:r></w:p><w:p><w:r><w:t>(green | loose)</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>4</w:t></w:r></w:p></w:tc></w:tr>` +
		`<w:tr><w:tc><w:p><w:r><w:t>Cake</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`<w:p><w:r><w:t>After the table.</w:t></w:r></w:p></w:body></w:document>`
	want := "Prices\n\n| Item | Price |\n| --- | --- |\n| Tea (green \\| loose) | 4 |\n| Cake |  |\n\nAfter the table."
	if got := wordText([]byte(doc)); got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}
