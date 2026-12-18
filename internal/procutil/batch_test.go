package procutil

import "testing"

func TestBatchCmdLine(t *testing.T) {
	got, err := batchCmdLine(`C:\Program Files\nodejs\npm.cmd`, []string{"test", "--", "-t", "a & b", `dir\`})
	if err != nil {
		t.Fatal(err)
	}
	if want := `cmd.exe /d /v:off /s /c ""C:\Program Files\nodejs\npm.cmd" "test" "--" "-t" "a & b" "dir\\""`; got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	for _, bad := range []string{`x" & calc & "`, "%PATH%", "a\nb"} {
		if _, err := batchCmdLine("npm.cmd", []string{bad}); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	if !isBatch("C:/x/MVN.CMD") || !isBatch("gradle.bat") || isBatch("node.exe") {
		t.Fatal("isBatch")
	}
}
