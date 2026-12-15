package apphome

import (
	"path/filepath"
	"strings"
)

// ProjectDirName is the folder in each project where Workflow Studio keeps its
// files (flows, chats, runs, tools, knowledge). Code builds paths to it
// with ProjectDir or ProjectRel, so renaming it is a change in one place.
const ProjectDirName = ".codegen"

// ProjectDir is the path of Workflow Studio's folder in the project at root, or
// of elem inside it: ProjectDir(root, "flows") is root/.codegen/flows.
func ProjectDir(root string, elem ...string) string {
	return filepath.Join(append([]string{root, ProjectDirName}, elem...)...)
}

// ProjectRel is the same path relative to the project, with forward
// slashes, as files are named in the UI, in prompts and in saved settings:
// ProjectRel("flows") is ".codegen/flows".
func ProjectRel(elem ...string) string {
	return filepath.ToSlash(filepath.Join(append([]string{ProjectDirName}, elem...)...))
}

// InProjectDir tells whether rel (relative to a project, either kind of
// slash) is Workflow Studio's folder or inside it.
func InProjectDir(rel string) bool {
	rel = filepath.ToSlash(rel)
	return rel == ProjectDirName || strings.HasPrefix(rel, ProjectDirName+"/")
}

// ExpandHome turns a leading "~" or "~/" (or "~\" on Windows) into the
// person's home folder. Anything else, and every path when the home folder
// is unknown, comes back unchanged.
func ExpandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !(filepath.Separator == '\\' && strings.HasPrefix(p, `~\`)) {
		return p
	}
	home, err := homeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}

// UserHome is the person's home folder, or "" when it is unknown. It goes
// through the same test hook as Home.
func UserHome() string {
	h, err := homeDir()
	if err != nil {
		return ""
	}
	return h
}
