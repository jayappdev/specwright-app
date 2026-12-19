package builtin

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestHTTPBatch(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]int{}
	var inFlight, most int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&inFlight, 1)
		defer atomic.AddInt32(&inFlight, -1)
		for {
			m := atomic.LoadInt32(&most)
			if n <= m || atomic.CompareAndSwapInt32(&most, m, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		seen[r.Method+" "+r.URL.Path]++
		count := seen[r.Method+" "+r.URL.Path]
		mu.Unlock()
		body, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/busy": // busy once, then fine
			if count == 1 {
				w.Header().Set("Retry-After", "0")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
		case "/down":
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		case "/text":
			_, _ = w.Write([]byte("plain words"))
			return
		case "/docs/page":
			_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><title>Refund rules</title><script>var x = 1;</script></head><body>
<h1>Refunds</h1><p>Within 30 days.</p>
<a href="limits#top">The <b>limits</b></a> <a href="/docs/page">again</a> <a href="https://other.example.com/x">elsewhere</a> <a href="mailto:a@b.c">mail</a> <a href="limits">dup</a>
</body></html>`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"path": "` + r.URL.Path + `", "auth": "` + r.Header.Get("Authorization") + `", "body": ` + firstStr(string(body), "null") + `, "data": {"price": 4, "skip": "x"}}`))
	}))
	defer srv.Close()
	b, _ := box(t)
	b.secret = func(_ context.Context, name string) (string, error) { return "tok-" + name, nil }

	// a url template over items, four at a time, only some fields kept
	items := []any{}
	for i := 1; i <= 8; i++ {
		items = append(items, map[string]any{"id": i})
	}
	var r BatchResult
	if err := json.Unmarshal([]byte(call(t, b, "http_batch", map[string]any{"url": srv.URL + "/orders/{{id}}", "items": items, "fields": []any{"path", "data.price"}, "auth_secret": "API"})), &r); err != nil {
		t.Fatal(err)
	}
	if r.Count != 8 || r.OK != 8 || most > 4 || most < 2 {
		t.Fatalf("%+v, at most %d at once", r, most)
	}
	first, _ := json.Marshal(r.Results[0].JSON)
	if r.Results[0].ID != 1.0 || string(first) != `{"data.price":4,"path":"/orders/1"}` || r.Results[7].URL != srv.URL+"/orders/8" {
		t.Fatalf("%+v %s", r.Results[0], first)
	}

	// retries: 429 then fine; a 503 that stays is retried and fails; text answers
	r = BatchResult{}
	_ = json.Unmarshal([]byte(call(t, b, "http_batch", map[string]any{"requests": []any{srv.URL + "/busy", srv.URL + "/down", srv.URL + "/text",
		map[string]any{"url": srv.URL + "/post", "method": "POST", "json": map[string]any{"n": 1}, "id": "p1"}}, "retries": 2})), &r)
	busy, down, text, post := r.Results[0], r.Results[1], r.Results[2], r.Results[3]
	if !busy.OK || busy.Attempts != 2 || down.OK || down.Attempts != 3 || down.Error != "answered 503 Service Unavailable" ||
		text.Body != "plain words" || !post.OK || post.ID != "p1" || r.OK != 3 || r.Failed != 1 {
		t.Fatalf("%+v", r)
	}
	if got, _ := json.Marshal(post.JSON); !strings.Contains(string(got), `"body":{"n":1}`) {
		t.Fatalf("post %s", got)
	}

	// a rate of 20 a second spaces 5 requests over about 200 ms
	start := time.Now()
	call(t, b, "http_batch", map[string]any{"requests": []any{srv.URL + "/a", srv.URL + "/b", srv.URL + "/c", srv.URL + "/d", srv.URL + "/e"}, "rate": 20.0, "concurrency": 5})
	if d := time.Since(start); d < 190*time.Millisecond {
		t.Fatalf("5 requests at 20 a second took %s", d)
	}
	out := call(t, b, "http_batch", map[string]any{"requests": []any{srv.URL + "/a", srv.URL + "/down"}, "retries": 0, "format": "text"})
	if !strings.HasPrefix(out, "2 requests: 1 ok, 1 failed.\n1. GET "+srv.URL+"/a → 200 OK\n2. GET "+srv.URL+"/down → answered 503") {
		t.Fatalf("text:\n%s", out)
	}

	// web pages as text: readable text, the title, and the links made
	// absolute, each once, without mail links or the page's scripts
	var pg BatchResult
	if err := json.Unmarshal([]byte(call(t, b, "http_batch", map[string]any{"requests": []any{srv.URL + "/docs/page", srv.URL + "/text"}, "as_text": true})), &pg); err != nil {
		t.Fatal(err)
	}
	p := pg.Results[0]
	if p.Title != "Refund rules" || !strings.Contains(p.Body, "Within 30 days.") || strings.Contains(p.Body, "var x") ||
		len(p.Links) != 3 || p.Links[0] != (BatchLink{Text: "The limits", URL: srv.URL + "/docs/limits"}) || p.Links[1].URL != srv.URL+"/docs/page" || p.Links[2].URL != "https://other.example.com/x" {
		t.Fatalf("%+v", p)
	}
	if q := pg.Results[1]; q.Body != "plain words" || q.Links != nil || q.Title != "" {
		t.Fatalf("not a page: %+v", q)
	}

	// an empty list, as a flow step gives when it has nothing to ask, sends
	// nothing and answers with no results
	for _, empty := range []any{[]any{}, "[]"} {
		if out := call(t, b, "http_batch", map[string]any{"requests": empty, "auth_secret": "API"}); !strings.Contains(out, `"count": 0`) || !strings.Contains(out, `"results": []`) {
			t.Fatalf("empty %v: %s", empty, out)
		}
	}

	for _, c := range []struct {
		a    map[string]any
		want string
	}{
		{map[string]any{}, "give requests"},
		{map[string]any{"url": srv.URL + "/{{id}}"}, "url needs items"},
		{map[string]any{"url": srv.URL + "/{{id}}", "items": []any{map[string]any{"x": 1}}}, "items[0] has no id"},
		{map[string]any{"requests": []any{"ftp://x"}}, "request 1 (ftp://x)"},
		{map[string]any{"requests": []any{"http://example.com/a"}, "auth_secret": "API"}, "only sent over https"},
		{map[string]any{"requests": []any{srv.URL}, "headers": map[string]any{"Authorization": "x"}}, "auth_secret"},
		{map[string]any{"requests": "[1"}, "not a JSON list"},
	} {
		if err := callErr(t, b, "http_batch", c.a); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.a, err, c.want)
		}
	}
}

func TestHTTPBatchSendsOut(t *testing.T) {
	for _, c := range []struct {
		a    map[string]any
		out  bool
		desc string
	}{
		{map[string]any{"requests": []any{"https://a.example/1", "https://a.example/2"}}, false, ""},
		{map[string]any{"requests": []any{"https://a.example/1", map[string]any{"url": "https://a.example/2", "method": "DELETE"}}}, true, "DELETE https://a.example/2"},
		{map[string]any{"url": "https://a.example/{{id}}", "items": []any{map[string]any{"id": 1}, map[string]any{"id": 2}}, "method": "POST"}, true, "2 requests that send data, the first POST https://a.example/1"},
		// a flow step's list filled in when it runs: listed for approval
		{map[string]any{"requests": "{{steps.list.output}}"}, true, "known only when it runs"},
		{map[string]any{"url": "https://a.example/{{id}}", "items": "{{steps.ids.output}}"}, false, ""},
		{map[string]any{"url": "https://a.example/{{id}}", "items": "{{steps.ids.output}}", "method": "PUT"}, true, "known only when it runs"},
		// as text, from a flow step
		{map[string]any{"requests": `[{"url": "https://a.example/1", "method": "PATCH"}]`}, true, "PATCH https://a.example/1"},
	} {
		out, desc := SendsOut("http_batch", c.a)
		if out != c.out || !strings.Contains(desc, c.desc) {
			t.Errorf("%v: %v %q", c.a, out, desc)
		}
	}
	if u := URLsOf("http_batch", map[string]any{"url": "http://10.0.0.{{n}}/", "items": []any{map[string]any{"n": 1}, map[string]any{"n": 2}}}); strings.Join(u, " ") != "http://10.0.0.1/ http://10.0.0.2/" {
		t.Fatalf("%v", u)
	}
}

// A secret typed where its name belongs must not come back in the error,
// which is shown and saved with the run.
func TestSecretValueNeverEchoesABadName(t *testing.T) {
	b := &Box{secret: func(_ context.Context, name string) (string, error) { return "x", nil }}
	token := "Nz" + "EyODQ3MjE3OTY4OmMw/7m74+5e"
	_, err := b.secretValue(context.Background(), token)
	if err == nil {
		t.Fatal("a token in place of a name was accepted")
	}
	if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "EyODQ3") {
		t.Fatalf("the error repeats what was given: %v", err)
	}
	if !strings.Contains(err.Error(), "name of a secret") {
		t.Fatalf("the error does not say what to give: %v", err)
	}
}
