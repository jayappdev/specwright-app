package builtin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const ordersPage = `<html><head><title>Orders</title></head><body>
<h1>Open orders</h1>
<table class="orders">
  <tr><th>Id</th><th>Customer</th><th>Total</th></tr>
  <tr data-id="1001"><td><a href="/o/1001">1001</a></td><td>Ann  Lee</td><td class="total">40.00</td></tr>
  <tr data-id="1002"><td><a href="o/1002?x=1">1002</a></td><td>Bo</td><td class="total">7.50</td></tr>
</table>
<a class="next" href="/orders?page=2">Next</a>
</body></html>`

func TestHTMLExtractItemsAndFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/orders":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(ordersPage))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	b, root := box(t)

	// rows: one object per item, fields looked for inside each, links absolute
	out := call(t, b, "html_extract", map[string]any{"url": srv.URL + "/orders", "items": "table.orders tr[data-id]",
		"fields": map[string]any{"id": ". @data-id", "customer": "td:nth-child(2)", "total": ".total", "link": "a @href"}})
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if len(rows) != 2 || rows[0]["id"] != "1001" || rows[0]["customer"] != "Ann Lee" || rows[1]["total"] != "7.50" ||
		rows[0]["link"] != srv.URL+"/o/1001" || rows[1]["link"] != srv.URL+"/o/1002?x=1" {
		t.Fatalf("%s", out)
	}

	// page fields, the first match or all of them
	out = call(t, b, "html_extract", map[string]any{"url": srv.URL + "/orders",
		"fields": map[string]any{"heading": "h1", "next": "a.next @href", "first_total": ".total"}})
	var one map[string]any
	_ = json.Unmarshal([]byte(out), &one)
	if one["heading"] != "Open orders" || one["next"] != srv.URL+"/orders?page=2" || one["first_total"] != "40.00" {
		t.Fatalf("%s", out)
	}
	out = call(t, b, "html_extract", map[string]any{"html": ordersPage, "all": true, "fields": map[string]any{"totals": ".total", "cells": "tr[data-id] td:first-child @html"}})
	if !strings.Contains(out, `"totals": [`) || !strings.Contains(out, `"40.00",`) || !strings.Contains(out, `<a href=\"/o/1001\">1001</a>`) {
		t.Fatalf("all:\n%s", out)
	}

	// from a workspace file, with the page's address for links
	_ = os.WriteFile(filepath.Join(root, "saved.html"), []byte(ordersPage), 0o644)
	out = call(t, b, "html_extract", map[string]any{"path": "saved.html", "base_url": "https://shop.example/x/", "fields": map[string]any{"next": "a.next @href"}})
	if !strings.Contains(out, `"next": "https://shop.example/orders?page=2"`) {
		t.Fatalf("path:\n%s", out)
	}

	// a changed page fails instead of giving nothing, unless that is allowed
	for args, want := range map[string]map[string]any{
		"no element on the page matches items":                {"html": ordersPage, "items": "ul.results li", "fields": map[string]any{"t": "a"}},
		`field "price" matched nothing on the page`:           {"html": ordersPage, "fields": map[string]any{"price": ".price", "h": "h1"}},
		`field "email" matched nothing in any of the 2 items`: {"html": ordersPage, "items": "tr[data-id]", "fields": map[string]any{"email": "a[href^=mailto] @href"}},
		"returned 404":        {"url": srv.URL + "/gone", "fields": map[string]any{"t": "h1"}},
		`field "t": selector`: {"html": ordersPage, "fields": map[string]any{"t": "td:hover"}},
		`give one of "url"`:   {"html": ordersPage, "url": srv.URL, "fields": map[string]any{"t": "h1"}},
		`give "fields"`:       {"html": ordersPage},
	} {
		if err := callErr(t, b, "html_extract", want); !strings.Contains(err.Error(), args) {
			t.Errorf("%v: %v, want %q", want, err, args)
		}
	}
	out = call(t, b, "html_extract", map[string]any{"html": ordersPage, "items": "ul li", "allow_empty": true, "fields": map[string]any{"t": "a"}})
	if out != "[]" {
		t.Fatalf("allow_empty: %s", out)
	}
	out = call(t, b, "html_extract", map[string]any{"html": ordersPage, "allow_empty": true, "fields": map[string]any{"p": ".price"}})
	if !strings.Contains(out, `"p": null`) {
		t.Fatalf("allow_empty field: %s", out)
	}
}
