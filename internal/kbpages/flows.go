package kbpages

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbskill"
)

// FlowSkillPath is where the Confluence flows' skill sits in their export:
// importing a flow puts it in the flow's own assets folder.
const FlowSkillPath = "skills/" + kbskill.ConfluenceSkillName + "/SKILL.md"

// flowExported is the export time written in the example bundles: fixed,
// so that generating them again changes nothing unless the flow or the
// skill did.
var flowExported = time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)

// FlowBundle packs a flow (a bare flow's JSON, as in
// examples/flows/confluence) with the Confluence knowledge skill, as a file
// Flows › Import takes: every AI step of the flow then follows the skill.
func FlowBundle(src []byte) ([]byte, error) {
	f, err := flow.Parse(src)
	if err != nil {
		return nil, err
	}
	if f.Name == "" || len(f.Nodes) == 0 {
		return nil, fmt.Errorf("%q is not a flow", f.ID)
	}
	f.Skills = []flow.Skill{{Path: FlowSkillPath, Name: "Confluence knowledge"}}
	b := flow.Bundle{Format: "specwright-flow", Version: 1, Exported: flowExported, Flow: f,
		Files: map[string]string{FlowSkillPath: base64.StdEncoding.EncodeToString([]byte(kbskill.ConfluenceSkill()))}}
	out, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}
