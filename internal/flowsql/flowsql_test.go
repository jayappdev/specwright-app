package flowsql

import "testing"

func TestSQLChatTables(t *testing.T) {
	got := ChatTables(`SELECT region FROM setup_sales JOIN "setup_targets" USING (region) WHERE note <> 'setup_sales_old' AND x.setup_sales2 = 1`, []string{"sales", "targets"})
	want := `SELECT region FROM sales JOIN "targets" USING (region) WHERE note <> 'setup_sales_old' AND x.setup_sales2 = 1`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
}
