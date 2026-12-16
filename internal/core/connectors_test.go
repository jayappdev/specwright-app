package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
)

func TestConnectors(t *testing.T) {
	stubKeychain(t)
	h, _ := flowHub(t)
	if _, err := h.SaveExtension(extension.Extension{Name: "pg-query", Desc: "Runs SQL on Postgres", Lang: "Bash", Scope: "project",
		Params:  []extension.Param{{Name: "host", Type: "string", Required: true}, {Name: "database", Type: "string", Required: true}, {Name: "sql", Type: "string", Required: true}},
		Command: jsonOf(`{"host":"%s","db":"%s","sql":"%s"}`, "{host:process.argv[1],db:process.argv[2],sql:process.argv[3]}") + " {{host}} {{database}} {{sql}}"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ApproveExtension("pg-query"); err != nil {
		t.Fatal(err)
	}
	if got := SuggestDynamic([]string{"host", "database", "sql", "url", "port"}); strings.Join(got, ",") != "sql,url" {
		t.Fatal(got)
	}
	// a required parameter is fixed or decided per call
	if _, err := h.SaveConnector(Connector{Name: "Sales DB", Tool: "pg-query", Fixed: map[string]string{"host": "db.local"}, Dynamic: []string{"sql"}}); err == nil || !strings.Contains(err.Error(), "database is required") {
		t.Fatal(err)
	}
	c, err := h.SaveConnector(Connector{Name: "Sales DB", Desc: "Orders and customers", Tool: "pg-query",
		Fixed: map[string]string{"host": "db.local", "database": "sales", "sql": "ignored: it is decided per call"}, Dynamic: []string{"sql"}})
	if err != nil || c.ID != "sales-db" || c.Fixed["sql"] != "" || len(c.Fixed) != 2 {
		t.Fatal(err, c)
	}
	// a call sets only the per-call values; the configuration is the connector's
	out, err := h.UseConnector(context.Background(), "sales-db", map[string]string{"sql": "SELECT 1"})
	if err != nil || !strings.Contains(out, `"host":"db.local"`) || !strings.Contains(out, `"sql":"SELECT 1"`) {
		t.Fatal(err, out)
	}
	if _, err := h.UseConnector(context.Background(), "sales-db", map[string]string{"host": "evil.example", "sql": "x"}); err == nil || !strings.Contains(err.Error(), "fixed configuration") {
		t.Fatal(err)
	}
	// the built-in lists them and runs one
	list, err := h.tools.Call(context.Background(), "use_connector", map[string]any{})
	if err != nil || !strings.Contains(list, `"sales-db" Sales DB: Orders and customers — values: sql`) {
		t.Fatal(err, list)
	}
	got, err := h.tools.Call(context.Background(), "use_connector", map[string]any{"connector": "sales-db", "values": map[string]any{"sql": "SELECT 2"}})
	if err != nil || !strings.Contains(got, `"sql":"SELECT 2"`) {
		t.Fatal(err, got)
	}
	// a chat is told the connectors imported into it
	if txt := h.connectorsText(h.Root(), []string{"sales-db"}); !strings.Contains(txt, `tool "connector:sales-db"`) || !strings.Contains(txt, "args: sql") {
		t.Fatal(txt)
	}
	if h.connectorsText(h.Root(), nil) != "" {
		t.Fatal("none imported")
	}
	if list, _ := h.Connectors(); len(list) != 1 {
		t.Fatal(list)
	}
	if err := h.DeleteConnector("sales-db"); err != nil {
		t.Fatal(err)
	}
	if list, _ := h.Connectors(); len(list) != 0 {
		t.Fatal(list)
	}
}

// A chat runs an imported connector with the query it decides; the result
// is session data; a connector imported later is told with the next message.
func TestChatUsesAConnector(t *testing.T) {
	stubKeychain(t)
	h, ws := flowHub(t)
	if _, err := h.SaveExtension(extension.Extension{Name: "pg-query", Desc: "Runs SQL", Lang: "Bash", Scope: "project",
		Params:  []extension.Param{{Name: "host", Type: "string", Required: true}, {Name: "sql", Type: "string", Required: true}},
		Command: `printf 'region,total\nEU,%s\n' {{host}}`}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ApproveExtension("pg-query"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveConnector(Connector{Name: "Sales DB", Tool: "pg-query", Fixed: map[string]string{"host": "42"}, Dynamic: []string{"sql"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveConnector(Connector{Name: "Stock DB", Tool: "pg-query", Fixed: map[string]string{"host": "7"}, Dynamic: []string{"sql"}}); err != nil {
		t.Fatal(err)
	}
	ag := &chatScript{replies: []string{
		"```specwright-run\n{\"tool\": \"connector:sales-db\", \"args\": {\"sql\": \"SELECT region, sum(total) FROM orders GROUP BY region\"}}\n```",
		"EU: 42.",
		"Stock is fine.",
	}}
	h.Agents.Add(ag)
	f := flow.New("ask-chat", "Ask chat")
	f.Nodes = append(f.Nodes, flow.Node{ID: "chat", Type: "chat", Instructions: "Answer."})
	f.Edges = []flow.Edge{{From: "start", To: "chat"}}
	if err := flow.Save(ws, f); err != nil {
		t.Fatal(err)
	}
	s, err := h.StartChatSession("ask-chat", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitChat(t, h, "ask-chat", s.ID, func(x chat.Session) bool { return x.Status == "ready" })
	if _, err := h.SetChatConnectors("ask-chat", s.ID, []string{"sales-db", "nope"}); err == nil {
		t.Fatal("an unknown connector is refused")
	}
	if _, err := h.SetChatConnectors("ask-chat", s.ID, []string{"sales-db"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SendChatMessage("ask-chat", s.ID, "Revenue by region?", nil); err != nil {
		t.Fatal(err)
	}
	ms := waitAnswer(t, h, "ask-chat", s.ID, 2)
	a := ms[len(ms)-1]
	if a.Text != "EU: 42." || len(a.Steps) != 1 || a.Steps[0].Tool != "connector:sales-db" || a.Steps[0].Error != "" || a.Steps[0].Data == "" || a.Steps[0].Title != "Sales DB" {
		t.Fatalf("%+v", a)
	}
	if !strings.Contains(ag.reqs[0].Prompt, `tool "connector:sales-db"`) || strings.Contains(ag.reqs[0].Prompt, "stock-db") {
		t.Fatal("the first prompt lists the imported connector only")
	}
	if !strings.Contains(ag.reqs[1].Prompt, "EU,42") {
		t.Fatalf("its result goes back: %s", ag.reqs[1].Prompt)
	}
	// imported later: the next message tells the AI already in the conversation
	if _, err := h.SetChatConnectors("ask-chat", s.ID, []string{"sales-db", "stock-db"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SendChatMessage("ask-chat", s.ID, "And stock?", nil); err != nil {
		t.Fatal(err)
	}
	waitAnswer(t, h, "ask-chat", s.ID, 4)
	last := ag.reqs[len(ag.reqs)-1]
	if !last.Resume || !strings.HasPrefix(last.Prompt, "THE PERSON CONNECTED DATA SOURCES") || !strings.Contains(last.Prompt, `"connector:stock-db"`) {
		t.Fatalf("%+v", last)
	}
	if x, _ := h.ChatSession("ask-chat", s.ID); x.ConnectorsNew {
		t.Fatal("told once")
	}
}

func TestPrepareConnectors(t *testing.T) {
	stubKeychain(t)
	h, _ := flowHub(t)
	for _, e := range []extension.Extension{
		{Name: "pg-query", Desc: "SQL", Lang: "Bash", Scope: "project", Params: []extension.Param{{Name: "sql", Type: "string", Required: true}},
			Secrets: []extension.Secret{{Name: "PG_PASSWORD"}}, Command: `echo {{sql}}`},
		{Name: "crm-api", Desc: "CRM", Lang: "Bash", Scope: "project", Params: []extension.Param{{Name: "q", Type: "string", Required: true}},
			Secrets: []extension.Secret{{Name: "CRM_TOKEN", Source: "env", Env: "CRM_TOKEN_FOR_TEST_UNSET"}}, Command: `echo {{q}}`},
	} {
		if _, err := h.SaveExtension(e); err != nil {
			t.Fatal(err)
		}
		if _, err := h.ApproveExtension(e.Name); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.SetProjectSecret("PG_PASSWORD", "s3cret", ""); err != nil {
		t.Fatal(err)
	}
	sales, err := h.SaveConnector(Connector{Name: "Sales DB", Tool: "pg-query", Dynamic: []string{"sql"}})
	if err != nil {
		t.Fatal(err)
	}
	crm, err := h.SaveConnector(Connector{Name: "CRM", Tool: "crm-api", Dynamic: []string{"q"}})
	if err != nil {
		t.Fatal(err)
	}
	cks, err := h.PrepareConnectors(context.Background(), []string{sales.ID, crm.ID, "gone"})
	if err != nil || len(cks) != 3 {
		t.Fatal(cks, err)
	}
	if !cks[0].Ready || !strings.Contains(cks[0].Note, "PG_PASSWORD (project)") {
		t.Fatalf("%+v", cks[0])
	}
	if cks[1].Ready || !strings.Contains(cks[1].Note, "credentials could not be got") {
		t.Fatalf("%+v", cks[1])
	}
	if cks[2].Ready || cks[2].Note != "this connector no longer exists" {
		t.Fatalf("%+v", cks[2])
	}
	note := notReadyText(cks)
	if !strings.Contains(note, "NOT READY NOW") || !strings.Contains(note, "connector:"+crm.ID) || strings.Contains(note, sales.ID) || strings.Contains(note, "s3cret") {
		t.Fatal(note)
	}
	if notReadyText(cks[:1]) != "" {
		t.Fatal("all ready: nothing to say")
	}
}

// A connector whose tool needs packages installs them on its first call
// only: later calls reuse them, and other packages are installed afresh.
func TestConnectorInstallsItsPackagesOnce(t *testing.T) {
	if _, err := exec.LookPath("npm"); err != nil {
		t.Skip("npm is not installed")
	}
	stubKeychain(t)
	h, _ := flowHub(t)
	lib := func(name string) string {
		dir := filepath.Join(t.TempDir(), name)
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"`+name+`","version":"1.0.0","main":"index.js"}`), 0o644)
		_ = os.WriteFile(filepath.Join(dir, "index.js"), []byte(`exports.rows = (q) => "`+name+` rows for " + q;`), 0o644)
		return name + "@file:" + dir
	}
	tool := extension.Extension{Name: "db-rows", Desc: "Reads rows.", Kind: "script", Lang: "Node.js", Scope: "project",
		Params: []extension.Param{{Name: "sql", Type: "string", Required: true}},
		Deps:   []string{lib("mylib")}, Script: `console.log(require("mylib").rows(process.argv[2]));`}
	save := func() {
		t.Helper()
		if _, err := h.SaveExtension(tool); err != nil {
			t.Fatal(err)
		}
		if _, err := h.ApproveExtension("db-rows"); err != nil {
			t.Fatal(err)
		}
	}
	save()
	if _, err := h.SaveConnector(Connector{Name: "Rows", Tool: "db-rows", Dynamic: []string{"sql"}}); err != nil {
		t.Fatal(err)
	}
	sub, unsub := h.Bus.Subscribe(64, func(e bus.Event) bool { return e.Type == "ext.install" })
	defer unsub()
	installs := func() (n int) {
		for {
			select {
			case <-sub:
				n++
			default:
				return n
			}
		}
	}
	call := func(want string) {
		t.Helper()
		out, err := h.UseConnector(context.Background(), "rows", map[string]string{"sql": "SELECT 1"})
		if err != nil || strings.TrimSpace(out) != want {
			t.Fatal(err, out)
		}
	}
	call("mylib rows for SELECT 1")
	call("mylib rows for SELECT 1")
	call("mylib rows for SELECT 1")
	if n := installs(); n != 1 {
		t.Fatalf("three calls installed the packages %d times, want once", n)
	}
	// other packages: installed again, with nothing left of the old ones
	tool.Deps, tool.Script = []string{lib("otherlib")}, `console.log(require("otherlib").rows(process.argv[2]));`
	save()
	call("otherlib rows for SELECT 1")
	if n := installs(); n != 1 {
		t.Fatalf("new packages installed %d times, want once", n)
	}
	if _, err := os.Stat(filepath.Join(h.Store.Dir(), "tmp", "test-db-rows", "node_modules", "mylib")); err == nil {
		t.Fatal("the old package is still there")
	}
}
