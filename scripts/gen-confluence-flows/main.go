// Command gen-confluence-flows writes the importable Confluence flows,
// examples/flows/confluence-*.flow.json, from their definitions in
// examples/flows/confluence/ and the knowledge skill (internal/kbskill), so
// the flows carry the skill as it is now.
//
//	go run ./scripts/gen-confluence-flows
package main

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"workflowstudio/internal/kbpages"
)

func main() {
	srcs, _ := filepath.Glob("examples/flows/confluence/*.json")
	if len(srcs) == 0 {
		slog.Error("no flows in examples/flows/confluence: run it from the repository's root")
		os.Exit(1)
	}
	for _, src := range srcs {
		data, err := os.ReadFile(src)
		if err != nil {
			slog.Error("read", "file", src, "err", err)
			os.Exit(1)
		}
		out, err := kbpages.FlowBundle(data)
		if err != nil {
			slog.Error("pack", "file", src, "err", err)
			os.Exit(1)
		}
		dst := filepath.Join("examples/flows", "confluence-"+strings.TrimSuffix(filepath.Base(src), ".json")+".flow.json")
		if err := os.WriteFile(dst, out, 0o644); err != nil {
			slog.Error("write", "file", dst, "err", err)
			os.Exit(1)
		}
		slog.Info("wrote", "file", dst)
	}
}
