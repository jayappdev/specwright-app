package builtin

// wait_until: check an address (GET) or a workspace file every few seconds
// until a condition holds (a status code, some text, a JSON value), or the
// time runs out. Flows that start a job (a build, an export, a deployment)
// use it to wait for the result instead of a fixed sleep. It only reads:
// the address gets GET or HEAD requests, never a body.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// WaitLimits: the longest wait and the shortest interval.
const (
	WaitMaxSeconds      = 3600
	WaitDefaultSeconds  = 300
	waitMinInterval     = 1
	waitDefaultInterval = 10
)

// waitLook is one check's result.
type waitLook struct {
	Status int    `json:"status,omitempty"`
	Exists bool   `json:"exists"`
	Value  any    `json:"value,omitempty"` // at json_path
	Body   string `json:"body,omitempty"`
	Error  string `json:"error,omitempty"`
}

type waitCond struct {
	status    int
	contains  string
	jsonPath  string
	equals    *string
	notEquals *string
	in        []string
}

// met says whether a look meets the condition, and why not.
func (c waitCond) met(l waitLook, isURL bool) (bool, string) {
	if l.Error != "" {
		return false, l.Error
	}
	if !isURL && !l.Exists {
		return false, "the file is not there yet"
	}
	if isURL {
		switch {
		case c.status != 0 && l.Status != c.status:
			return false, fmt.Sprintf("status %d, waiting for %d", l.Status, c.status)
		case c.status == 0 && l.Status >= 400:
			return false, fmt.Sprintf("status %d", l.Status)
		}
	}
	if c.contains != "" && !strings.Contains(l.Body, c.contains) {
		return false, fmt.Sprintf("no %q yet", c.contains)
	}
	if c.jsonPath != "" {
		v := waitText(l.Value)
		switch {
		case l.Value == nil && c.notEquals == nil:
			return false, c.jsonPath + " is not there"
		case c.equals != nil && v != *c.equals:
			return false, fmt.Sprintf("%s is %q", c.jsonPath, v)
		case c.notEquals != nil && v == *c.notEquals:
			return false, fmt.Sprintf("%s is still %q", c.jsonPath, v)
		case len(c.in) > 0 && !slices.Contains(c.in, v):
			return false, fmt.Sprintf("%s is %q", c.jsonPath, v)
		}
	}
	return true, ""
}

func waitText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// waitSleep waits between checks (tests make it instant).
var waitSleep = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func waitUntil(ctx context.Context, b *Box, a args) (string, error) {
	rawURL, path := strings.TrimSpace(a.str("url")), strings.TrimSpace(a.str("path"))
	if (rawURL == "") == (path == "") {
		return "", errors.New("give url (an address to GET) or path (a workspace file), not both")
	}
	c := waitCond{status: a.num("status", 0, 0, 599), contains: a.str("contains"), jsonPath: strings.TrimSpace(a.str("json_path")), in: a.strs("in")}
	if _, ok := a["equals"]; ok {
		s := waitText(a["equals"])
		c.equals = &s
	}
	if _, ok := a["not_equals"]; ok {
		s := waitText(a["not_equals"])
		c.notEquals = &s
	}
	if c.jsonPath == "" && (c.equals != nil || c.notEquals != nil || len(c.in) > 0) {
		return "", errors.New("equals, not_equals and in need json_path: where the value is in the JSON answer")
	}
	interval := time.Duration(a.num("interval_seconds", waitDefaultInterval, waitMinInterval, 600)) * time.Second
	limit := time.Duration(a.num("timeout_seconds", WaitDefaultSeconds, 1, WaitMaxSeconds)) * time.Second
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	var abs, what string
	if path != "" {
		var err error
		if abs, what, err = b.resolve(path); err != nil {
			return "", err
		}
	} else {
		method := strings.ToUpper(firstStr(strings.TrimSpace(a.str("method")), "GET"))
		if method != "GET" && method != "HEAD" {
			return "", errors.New("wait_until only reads: method is GET or HEAD")
		}
		what = method + " " + rawURL
	}
	look := func() waitLook {
		var l waitLook
		var data []byte
		if path != "" {
			d, err := os.ReadFile(abs)
			if errors.Is(err, os.ErrNotExist) {
				return l
			}
			if err != nil {
				l.Error = err.Error()
				return l
			}
			l.Exists, data = true, d
		} else {
			rctx, rcancel := context.WithTimeout(ctx, min(interval+20*time.Second, limit))
			defer rcancel()
			x := args{}
			for k, v := range a {
				x[k] = v
			}
			x["method"] = strings.ToUpper(firstStr(strings.TrimSpace(a.str("method")), "GET"))
			delete(x, "body")
			delete(x, "json")
			req, err := b.prepareRequest(rctx, x)
			if err != nil {
				l.Error = err.Error()
				return l
			}
			resp, err := b.client(min(interval+20*time.Second, limit)).Do(req)
			if err != nil {
				l.Error = "the request failed: " + err.Error()
				return l
			}
			data, _ = io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			resp.Body.Close()
			l.Status, l.Exists = resp.StatusCode, true
		}
		l.Body = string(data)
		if c.jsonPath != "" {
			var j any
			if json.Unmarshal(data, &j) == nil {
				l.Value, _ = digPath(j, c.jsonPath)
			}
		}
		return l
	}
	start := time.Now()
	checks := 0
	var last waitLook
	why := ""
	for {
		checks++
		last = look()
		ok, reason := c.met(last, rawURL != "")
		if ok {
			return waitReport(a, what, true, checks, time.Since(start), last, c, ""), nil
		}
		why = reason
		if err := waitSleep(ctx, interval); err != nil {
			break
		}
	}
	if ctxErr := ctx.Err(); errors.Is(ctxErr, context.Canceled) {
		return "", ctxErr
	}
	out := waitReport(a, what, false, checks, time.Since(start), last, c, why)
	if strings.EqualFold(a.str("if_timeout"), "continue") {
		return out, nil
	}
	return out, fmt.Errorf("gave up after %s (%d checks): %s", time.Since(start).Round(time.Second), checks, why)
}

func waitReport(a args, what string, met bool, checks int, took time.Duration, l waitLook, c waitCond, why string) string {
	if strings.EqualFold(a.str("format"), "json") {
		out := map[string]any{"met": met, "checks": checks, "seconds": int(took.Seconds()), "status": l.Status, "exists": l.Exists}
		if c.jsonPath != "" {
			out["value"] = l.Value
		}
		if !met {
			out["waiting_for"] = why
		}
		var j any
		if json.Unmarshal([]byte(l.Body), &j) == nil {
			out["json"] = j
		} else {
			out["body"] = clipWait(l.Body, a.num("max_chars", 4000, 200, 200000))
		}
		return toJSON(out)
	}
	head := fmt.Sprintf("Met after %d check%s in %s: %s", checks, map[bool]string{true: "", false: "s"}[checks == 1], took.Round(time.Second), what)
	if !met {
		head = fmt.Sprintf("Not met after %d checks in %s: %s (%s)", checks, took.Round(time.Second), what, why)
	}
	if l.Status != 0 {
		head += fmt.Sprintf(" → %d", l.Status)
	}
	if c.jsonPath != "" {
		head += fmt.Sprintf("; %s = %s", c.jsonPath, waitText(l.Value))
	}
	if l.Body == "" {
		return head
	}
	return head + "\n\n" + clipWait(l.Body, a.num("max_chars", 4000, 200, 200000))
}

func clipWait(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + fmt.Sprintf("\n… %d more characters", len(s)-n)
}
