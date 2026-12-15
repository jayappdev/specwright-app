package core

import (
	"regexp"
	"strings"

	"workflowstudio/internal/workflow"
)

// Which kind of work a sentence describes ("orders fail with HTTP 500",
// "upgrade to Spring Boot 3", "move the reports to PostgreSQL"), by the
// words in it, at no AI cost. It is a suggestion: the person confirms it.

// TrackSuggestion is the kind of work suggested for a sentence.
type TrackSuggestion struct {
	Track string `json:"track"`
	Name  string `json:"name"`
	Why   string `json:"why"`  // the words that point to it
	Step  string `json:"step"` // the step the sentence goes into
}

var trackWords = []struct {
	track string
	words []string
}{
	{workflow.TrackBugfix, []string{"bug", "bugs", "error", "errors", "fail", "fails", "failing", "failed", "failure", "crash", "crashes", "exception", "broken", "wrong", "incorrect", "regression", "500", "404", "timeout", "times out", "not working", "doesn't work", "does not work", "stack trace", "npe", "null pointer", "hangs", "freezes", "defect", "issue"}},
	{workflow.TrackMigrate, []string{"migrate", "migration", "move to", "moving to", "move from", "port to", "switch to", "switch from", "replace the database", "oracle", "postgres", "postgresql", "mysql", "sql server", "mongodb", "dynamodb", "aws", "azure", "gcp", "kafka", "rabbitmq", "on-prem", "cloud", "microservice", "microservices", "monolith", "cutover", "data migration"}},
	{workflow.TrackModernize, []string{"upgrade", "upgrading", "modernize", "modernise", "modernization", "deprecated", "end of life", "eol", "unsupported", "java 8", "java 11", "java 17", "java 21", "spring boot", "jakarta", ".net", "dotnet", "net core", "angular", "react 18", "react 19", "python 2", "python 3", "node 18", "node 20", "node 22", "framework version", "new version", "latest version", "vulnerab", "cve", "dependency", "dependencies", "library versions"}},
	{workflow.TrackRefactor, []string{"refactor", "refactoring", "clean up", "cleanup", "restructure", "reorganize", "extract", "split", "simplify", "decouple", "tech debt", "technical debt", "duplication", "duplicate code", "readability", "maintainability", "rename", "untangle", "without changing behaviour", "without changing behavior"}},
	{workflow.TrackFeature, []string{"new project", "from scratch", "new app", "new application", "new service", "greenfield", "start a project", "build an app"}},
}

var wordRE = regexp.MustCompile(`[a-z0-9.+#-]+`)

// SuggestTrack picks the kind of work a sentence describes; Change existing
// code when nothing points elsewhere.
func SuggestTrack(text string) TrackSuggestion {
	low := " " + strings.Join(wordRE.FindAllString(strings.ToLower(text), -1), " ") + " "
	best, bestN := workflow.TrackChange, 0
	var why []string
	for _, tw := range trackWords {
		var hit []string
		for _, w := range tw.words {
			if strings.Contains(low, " "+w+" ") || (strings.HasSuffix(w, "vulnerab") && strings.Contains(low, w)) {
				hit = append(hit, w)
			}
		}
		if len(hit) > bestN {
			best, bestN, why = tw.track, len(hit), hit
		}
	}
	s := TrackSuggestion{Track: best, Name: "New feature"}
	if t := workflow.TrackByID(best); t != nil {
		s.Name = t.Name
		for _, st := range t.Steps {
			if strings.TrimSpace(st.Input) == "" {
				s.Step = st.ID
				break
			}
		}
	} else {
		s.Step = "specify"
	}
	if len(why) > 0 {
		s.Why = "it mentions " + quoteList(why)
	} else {
		s.Why = "nothing points to a bug, an upgrade, a migration or a refactoring"
	}
	return s
}

func quoteList(l []string) string {
	if len(l) > 3 {
		l = l[:3]
	}
	q := make([]string, len(l))
	for i, w := range l {
		q[i] = "“" + w + "”"
	}
	return strings.Join(q, ", ")
}
