package kbfiles

import (
	"bytes"
	"compress/zlib"
	"encoding/ascii85"
	"fmt"
	"strings"
	"testing"
)

// buildPDF writes objects 1..n (no cross-reference table: the reader scans).
// A stream object is given as [2]string{dict, data}; data is compressed
// when the dict is exactly "/Filter /FlateDecode".
func buildPDF(objs ...any) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.7\n")
	for i, o := range objs {
		fmt.Fprintf(&b, "%d 0 obj\n", i+1)
		switch v := o.(type) {
		case string:
			b.WriteString(v)
		case [2]string:
			data := []byte(v[1])
			if v[0] == "/Filter /FlateDecode" { // compressed here; other filters: data as given
				var z bytes.Buffer
				w := zlib.NewWriter(&z)
				w.Write(data)
				w.Close()
				data = z.Bytes()
			}
			fmt.Fprintf(&b, "<< %s /Length %d >>\nstream\n", v[0], len(data))
			b.Write(data)
			b.WriteString("\nendstream")
		}
		b.WriteString("\nendobj\n")
	}
	b.WriteString("trailer\n<< /Root 1 0 R >>\n%%EOF\n")
	return b.Bytes()
}

func TestPDFSimpleFonts(t *testing.T) {
	pdf := buildPDF(
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [4 0 R 3 0 R] /Count 2 /Resources << /Font << /F1 5 0 R >> >> >>",
		"<< /Type /Page /Parent 2 0 R /Contents 7 0 R >>",
		"<< /Type /Page /Parent 2 0 R /Contents [6 0 R] >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		[2]string{"/Filter /FlateDecode", "BT /F1 12 Tf 72 720 Td (Invoice \\(draft\\)) Tj 0 -14 Td [(Total:)-250(42) 5 (0 EUR)] TJ T* (Caf\\351 \\200 5) ' ET"},
		[2]string{"", "BT /F1 10 Tf 1 0 0 1 72 700 Tm (Second) Tj 1 0 0 1 130 700 Tm (page) Tj 1 0 0 1 72 680 Tm <48690A> Tj ET"},
	)
	pages, err := PDFPages(pdf)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 {
		t.Fatalf("pages: %q", pages)
	}
	if want := "Invoice (draft)\nTotal: 420 EUR\nCafé € 5"; pages[0] != want {
		t.Fatalf("page 1 (the first kid):\n%q\nwant\n%q", pages[0], want)
	}
	if want := "Second page\nHi"; pages[1] != want {
		t.Fatalf("page 2:\n%q\nwant\n%q", pages[1], want)
	}
	txt, _ := PDFText(pdf)
	if !strings.HasPrefix(txt, "## Page 1\n\nInvoice") || !strings.Contains(txt, "## Page 2\n\nSecond") {
		t.Fatal(txt)
	}
}

func TestPDFToUnicodeAndObjectStreams(t *testing.T) {
	cmap := "/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n1 begincodespacerange <0000> <FFFF> endcodespacerange\n" +
		"2 beginbfchar <0003> <0020> <0010> <00E9> endbfchar\n" +
		"2 beginbfrange <0020> <0039> <0041> <0040> <0041> [<006F> <006B>] endbfrange\nendcmap end end"
	// objects 3 (page) and 4 (font) are inside the object stream 6
	inner := "<< /Type /Page /Parent 2 0 R /Resources << /Font << /C0 4 0 R >> >> /Contents 7 0 R >> " +
		"<< /Type /Font /Subtype /Type0 /BaseFont /ABC+Font /ToUnicode 5 0 R >>"
	off := strings.Index(inner, " << /Type /Font") + 1
	head := fmt.Sprintf("3 0 4 %d ", off)
	// numbering by hand: 1 catalog, 2 pages, 5 the CMap, 6 the object stream, 7 the content
	var b bytes.Buffer
	b.WriteString("%PDF-1.5\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	stream := func(num int, dict, data string) {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		w.Write([]byte(data))
		w.Close()
		fmt.Fprintf(&b, "%d 0 obj\n<< %s /Filter /FlateDecode /Length %d >>\nstream\n", num, dict, z.Len())
		b.Write(z.Bytes())
		b.WriteString("\nendstream\nendobj\n")
	}
	stream(5, "", cmap)
	stream(6, fmt.Sprintf("/Type /ObjStm /N 2 /First %d", len(head)), head+inner)
	stream(7, "", "BT /C0 11 Tf 72 700 Td <0020002100220003004000410010> Tj ET")
	pages, err := PDFPages(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0] != "ABC oké" {
		t.Fatalf("%q", pages)
	}
}

func TestPDFASCII85(t *testing.T) {
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write([]byte("BT (Encoded twice) Tj ET"))
	w.Close()
	a := make([]byte, ascii85.MaxEncodedLen(z.Len()))
	a = a[:ascii85.Encode(a, z.Bytes())]
	pdf := buildPDF(
		"<< /Type /Page /Contents 2 0 R >>",
		[2]string{"/Filter [ /ASCII85Decode /FlateDecode ]", string(a) + "~>"},
	)
	if pages, err := PDFPages(pdf); err != nil || len(pages) != 1 || pages[0] != "Encoded twice" {
		t.Fatalf("%q %v", pages, err)
	}
}

func TestPDFRefusals(t *testing.T) {
	if _, err := PDFPages([]byte("hello")); err == nil {
		t.Fatal("not a PDF: want an error")
	}
	enc := buildPDF("<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [] >>", "<< /Filter /Standard /V 2 >>")
	enc = bytes.Replace(enc, []byte("<< /Root 1 0 R >>"), []byte("<< /Root 1 0 R /Encrypt 3 0 R >>"), 1)
	if _, err := PDFPages(enc); err != ErrPDFEncrypted {
		t.Fatalf("encrypted: %v", err)
	}
	// a broken stream and a missing page tree do not stop the rest
	pdf := buildPDF(
		"<< /Type /Page /Contents 2 0 R /Resources << >> >>",
		[2]string{"/Filter /FlateDecode", "BT (Still here) Tj ET"},
	)
	pdf = bytes.Replace(pdf, []byte("/Filter /FlateDecode"), []byte("/Filter /DCTDecode"), 1)
	if pages, err := PDFPages(pdf); err != nil || len(pages) != 1 || pages[0] != "" {
		t.Fatalf("%q %v", pages, err)
	}
}

// A damaged or hostile file is an error or empty text, never a crash.
func FuzzPDFPages(f *testing.F) {
	f.Add(buildPDF("<< /Type /Page /Contents 2 0 R >>", [2]string{"/Filter /FlateDecode", "BT /F1 9 Tf 1 0 0 1 5 5 Tm (x) Tj [(a) -300 (b)] TJ ET"}))
	f.Add([]byte("%PDF-1.4\n1 0 obj << /Type /ObjStm /N 3 /First 2 >> stream\n1 99 2 x\nendstream endobj"))
	f.Add([]byte("%PDF-1.4\n3 0 obj << /Type /Page /Contents [4 0 R] /Resources << /Font << /F 5 0 R >> >> >> endobj 5 0 obj << /ToUnicode 6 0 R /Widths [ 1 2 /FirstChar -9 >> endobj 6 0 obj << >> stream\nbeginbfrange <00> <FFFFFFFF> <0041> endbfrange\nendstream"))
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = PDFPages(b)
	})
}
