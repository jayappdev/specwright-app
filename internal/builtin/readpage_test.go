package builtin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadablePage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/doc":
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<html><head><title>Runbook</title></head><body><h1>Deploy</h1><p>Step one.</p></body></html>")
		case "/old":
			http.Redirect(w, r, "/doc", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	final, title, text, err := ReadablePage(context.Background(), srv.URL+"/old", 0)
	if err != nil || title != "Runbook" || !strings.Contains(text, "Step one.") || !strings.HasSuffix(final, "/doc") {
		t.Fatalf("%q %q %q %v", final, title, text, err)
	}
	if _, _, _, err := ReadablePage(context.Background(), srv.URL+"/gone", 0); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
	if _, _, _, err := ReadablePage(context.Background(), "file:///etc/passwd", 0); err == nil {
		t.Fatal("only web addresses")
	}
}
