package core

import (
	"strings"
	"testing"

	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
)

// skills in a flow step's or a chat's prompt: read first or on demand, at
// the current version or a pinned one
func TestSkillsBlock(t *testing.T) {
	h, _ := flowHub(t)
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: "api", Content: "---\nname: api\ndescription: REST conventions\n---\none\n"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: "api", Content: "---\nname: api\ndescription: REST conventions\n---\ntwo\n", OldPath: ".codegen/skills/project/api/SKILL.md"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.SaveProjectLibrary(LibrarySave{Kind: "skill", Name: "style", Content: "---\nname: style\ndescription: How we write\n---\n"}); err != nil {
		t.Fatal(err)
	}
	api, style := ".codegen/skills/project/api/SKILL.md", ".codegen/skills/project/style/SKILL.md"
	f := &flow.Flow{Skills: []flow.Skill{{Path: api, Version: "v1"}, {Path: style, Mode: "demand"}}}
	got := h.aiSuffix(f, nil, flow.Data{})
	if !strings.Contains(got, "## Skills (read these files and follow them)\n- .codegen/skill-versions/api/v1/SKILL.md") || strings.Contains(got, "- "+api) {
		t.Fatalf("pinned:\n%s", got)
	}
	if !strings.Contains(got, "## Skills on demand (read one with read_file only when the question or task needs it, then follow it)\n- style: How we write — `"+style+"`") {
		t.Fatalf("on demand:\n%s", got)
	}
	if h.flowSkills(f) != ".codegen/skill-versions/api/v1/SKILL.md\n"+style {
		t.Fatalf("{{skills}}: %q", h.flowSkills(f))
	}
	// a step's own skills, once each; a version not saved: the current one
	n := &flow.Node{Skills: []flow.Skill{{Path: style}, {Path: api, Version: "v9"}}, FlowSkillsOff: true}
	got = h.aiSuffix(f, n, flow.Data{})
	if !strings.Contains(got, "- "+style+"\n- "+api+"\n") || strings.Contains(got, "on demand") {
		t.Fatalf("step:\n%s", got)
	}

	// a chat: the Chatflow's skills and the conversation's
	ag := &chatScript{replies: []string{"One.", "Two."}}
	h.Agents.Add(ag)
	cf := flow.New("ask-chat", "Ask chat")
	cf.Skills = []flow.Skill{{Path: api}}
	cf.Nodes = append(cf.Nodes, flow.Node{ID: "chat", Type: "chat", Instructions: "Answer."})
	cf.Edges = []flow.Edge{{From: "start", To: "chat"}}
	if err := flow.Save(h.Root(), cf); err != nil {
		t.Fatal(err)
	}
	s, err := h.StartChatSession("ask-chat", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitChat(t, h, "ask-chat", s.ID, func(x chat.Session) bool { return x.Status == "ready" })
	if _, err := h.SetChatSkills("ask-chat", s.ID, []chat.Skill{{Path: "/etc/passwd"}}); err == nil {
		t.Fatal("a skill is a project file")
	}
	if _, err := h.SendChatMessage("ask-chat", s.ID, "Hi?", nil); err != nil {
		t.Fatal(err)
	}
	waitAnswer(t, h, "ask-chat", s.ID, 2)
	if !strings.Contains(ag.reqs[0].Prompt, "## Skills (read these files and follow them)\n- "+api) {
		t.Fatalf("the Chatflow's skills:\n%s", ag.reqs[0].Prompt)
	}
	// added mid-conversation: the next message tells the AI
	if x, err := h.SetChatSkills("ask-chat", s.ID, []chat.Skill{{Path: style, Mode: "demand"}, {Path: style}}); err != nil || len(x.Skills) != 1 || !x.SkillsNew {
		t.Fatalf("%+v %v", x, err)
	}
	if _, err := h.SendChatMessage("ask-chat", s.ID, "More?", nil); err != nil {
		t.Fatal(err)
	}
	waitAnswer(t, h, "ask-chat", s.ID, 4)
	last := ag.reqs[len(ag.reqs)-1]
	if !last.Resume || !strings.HasPrefix(last.Prompt, "THE PERSON ADDED SKILLS TO THIS CONVERSATION:") || !strings.Contains(last.Prompt, "- style: How we write") {
		t.Fatalf("%+v", last.Prompt)
	}
	if x, _ := h.ChatSession("ask-chat", s.ID); x.SkillsNew {
		t.Fatal("told once")
	}
}
