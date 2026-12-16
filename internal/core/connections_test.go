package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/extension"
)

func TestConnectorWithProjectCredentials(t *testing.T) {
	stubKeychain(t)
	h, root := flowHub(t)
	t.Setenv("CONN_TEST_TOKEN", "") // not from the environment
	os.Unsetenv("CONN_TEST_TOKEN")
	if _, err := h.SaveExtension(extension.Extension{Name: "orders-api", Desc: "Lists the orders of a region", Lang: "Bash", Scope: "project",
		Params:  []extension.Param{{Name: "region", Type: "string", Required: true}},
		Secrets: []extension.Secret{{Name: "CONN_TEST_TOKEN", Desc: "API token"}},
		Command: jsonOf(`[{"region":"%s","token":"%s"}]`, "[{region:process.argv[1],token:process.argv[2]}]") + ` {{region}} "$CONN_TEST_TOKEN"`}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ApproveExtension("orders-api"); err != nil {
		t.Fatal(err)
	}
	// no credential yet: it is to be asked for
	if st := h.SecretInfo([]extension.Secret{{Name: "CONN_TEST_TOKEN"}}); st[0].Via != "ask" {
		t.Fatalf("%+v", st)
	}
	// saved for the project: found behind the scenes, no prompt
	if err := h.SetProjectSecret("CONN_TEST_TOKEN", "tok-777", "Used by the tool orders-api"); err != nil {
		t.Fatal(err)
	}
	if st := h.SecretInfo([]extension.Secret{{Name: "CONN_TEST_TOKEN"}}); st[0].Via != "project" {
		t.Fatalf("%+v", st)
	}
	d, err := h.RunConnector("orders-api", map[string]string{"region": "EU"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != "data" || !strings.HasPrefix(d.Path, ".codegen/connections/orders-api/") || !strings.HasSuffix(d.Path, ".json") {
		t.Fatalf("%+v", d)
	}
	b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(d.Path)))
	if !strings.Contains(string(b), `"region":"EU"`) || strings.Contains(string(b), "tok-777") {
		t.Fatalf("the data is saved, its secret redacted: %s", b)
	}
	// this session's value wins over the project's
	h.SetSecret("CONN_TEST_TOKEN", "tok-session")
	if st := h.SecretInfo([]extension.Secret{{Name: "CONN_TEST_TOKEN"}}); st[0].Via != "session" {
		t.Fatalf("%+v", st)
	}
	h.SetSecret("CONN_TEST_TOKEN", "")
	// parameters saved for the project, and forgotten
	all, err := h.SaveToolConnection("orders-api", map[string]string{"region": "US", "empty": " "})
	if err != nil || all["orders-api"].Args["region"] != "US" || len(all["orders-api"].Args) != 1 {
		t.Fatal(err, all)
	}
	if all, _ = h.ToolConnections(); all["orders-api"].Args["region"] != "US" {
		t.Fatal(all)
	}
	if all, _ = h.SaveToolConnection("orders-api", nil); len(all) != 0 {
		t.Fatal(all)
	}
	// an unknown tool, or a missing required parameter, is refused
	if _, err := h.RunConnector("no-such-tool", nil); err == nil || !strings.Contains(err.Error(), "no tool") {
		t.Fatal(err)
	}
	if _, err := h.RunConnector("orders-api", nil); err == nil {
		t.Fatal("region is required")
	}
}
