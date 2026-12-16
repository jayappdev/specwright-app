package kbskill

import (
	"path"
	"regexp"
	"strings"
)

// Section is a piece of a document under its heading path ("A › B").
type Section struct {
	Heading string
	Text    string
}

// ClassifyDoc classifies each section of a document, in order. A marker
// in a section wins; the passages after it under the same heading take
// its class; a section under a marked heading keeps that heading's kind;
// the rest is guessed from its words, at no AI cost.
func ClassifyDoc(doc string, secs []Section) []Class {
	out := make([]Class, len(secs))
	marked := map[string]Class{} // by heading path
	for i, s := range secs {
		if c, ok := ParseMarker(s.Text); ok {
			marked[s.Heading] = c
			out[i] = c
			continue
		}
		if c, ok := marked[s.Heading]; ok && s.Heading != "" {
			out[i] = c
			continue
		}
		g, strong := guess(doc, s.Heading, s.Text)
		// under a marked heading: its kind, the type guessed within it,
		// unless the words say clearly otherwise
		for h := s.Heading; h != ""; {
			i := strings.LastIndex(h, " › ")
			if i < 0 {
				break
			}
			h = h[:i]
			if c, ok := marked[h]; ok {
				if g.Kind != c.Kind && !strong {
					g = Class{Kind: c.Kind, Type: guessType(c.Kind, strings.ToLower(s.Heading+"\n"+s.Text))}
				}
				break
			}
		}
		out[i] = g
	}
	return out
}

// technical files: code and configuration
var techExt = map[string]bool{
	".go": true, ".js": true, ".jsx": true, ".ts": true, ".tsx": true, ".py": true, ".java": true, ".kt": true, ".cs": true,
	".rb": true, ".php": true, ".rs": true, ".c": true, ".h": true, ".cpp": true, ".swift": true, ".scala": true, ".sh": true,
	".ps1": true, ".sql": true, ".yaml": true, ".yml": true, ".toml": true, ".ini": true, ".conf": true, ".tf": true,
	".proto": true, ".graphql": true, ".gradle": true, ".xml": true, ".env": true, ".dockerfile": true,
}

var (
	reWord     = regexp.MustCompile(`[a-z][a-z0-9_-]*`)
	reFence    = regexp.MustCompile("(?m)^\\s*```")
	reInline   = regexp.MustCompile("`[^`\n]+`")
	rePathish  = regexp.MustCompile(`(?:^|\s)(?:/[\w.-]+){2,}|\b[\w-]+\.(?:go|js|ts|py|java|sql|ya?ml|json|xml|sh|tf|proto)\b`)
	reIdent    = regexp.MustCompile(`\b[a-z]+[A-Z][A-Za-z0-9]+\b|\b[a-z]+_[a-z0-9_]+\b`)
	reHTTP     = regexp.MustCompile(`(?i)\b(?:GET|POST|PUT|PATCH|DELETE)\s+/`)
	reSteps    = regexp.MustCompile(`(?m)^\s*\d+[.)]\s`)
	reMust     = regexp.MustCompile(`\b(must|must not|never|always|shall|may not|cannot|is not allowed|are not allowed|only if|only when|at least|at most|no later than|within \d+|eligible|required to|is required|are required|not permitted|prohibited|mandatory)\b`)
	reDefine   = regexp.MustCompile(`\b(means|is defined as|refers to|is called|also called|also known as|stands for)\b`)
	reMetric   = regexp.MustCompile(`\b(kpi|metric|target|rate|ratio|percentage|average|formula|measured|per month|per year|per quarter)\b`)
	reDecision = regexp.MustCompile(`\b(we decided|was decided|decision|chose|chosen|instead of|trade-off|rationale)\b`)
	reRole     = regexp.MustCompile(`\b(responsible for|accountable|owner of|approver|approves|in charge of|reports to|team lead|manager)\b`)
)

var techWords = wordSet(`api apis endpoint endpoints http https json yaml xml sql select insert update delete join table tables column columns schema
schemas database databases db config configuration configure env environment variable variables deploy deployment deployed server servers
service services microservice function functions class classes method methods error errors exception exceptions stack trace log logs logging
install installed command commands cli script scripts repo repository branch build builds docker container kubernetes k8s pod port url urls
token oauth query queries index cache queue kafka topic version versions library package packages module modules parameter parameters
payload request requests response responses status code codebase compile runtime timeout retry retries latency cpu memory disk host hosts
cluster node nodes webhook integration pipeline ci cd terraform lambda bucket s3 sdk framework migration backend frontend rest graphql grpc`)

var bizWords = wordSet(`customer customers client clients policy policies rule rules eligible eligibility approval approve approved manager
managers contract contracts invoice invoices payment payments refund refunds price prices pricing discount discounts revenue cost costs
kpi target targets process processes role roles responsibility responsibilities regulation regulations compliance legal definition market
product products order orders account accounts employee employees supplier suppliers vendor vendors budget report quarter sales purchase
purchases customer-facing business capability capabilities stakeholder stakeholders agreement agreements fee fees claim claims member
members subscription subscriptions partner partners finance financial tax taxes audit risk risks warranty delivery deliveries shipment`)

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

// Guess classifies a section from its words and its document's name.
func Guess(doc, heading, text string) Class {
	c, _ := guess(doc, heading, text)
	return c
}

// guess also says whether the words leave little doubt.
func guess(doc, heading, text string) (Class, bool) {
	low := strings.ToLower(heading + "\n" + text)
	tech, biz := 0.0, 0.0
	for _, w := range reWord.FindAllString(low, -1) {
		if techWords[w] {
			tech++
		}
		if bizWords[w] {
			biz++
		}
	}
	tech += 4 * float64((len(reFence.FindAllString(text, -1))+1)/2) // code blocks
	tech += 0.7 * float64(len(reInline.FindAllString(text, -1)))
	tech += 1.5 * float64(len(rePathish.FindAllString(text, -1)))
	tech += 0.5 * float64(len(reIdent.FindAllString(text, -1)))
	tech += 3 * float64(len(reHTTP.FindAllString(text, -1)))
	biz += 1.5 * float64(len(reMust.FindAllString(low, -1)))
	biz += 1.0 * float64(len(reDefine.FindAllString(low, -1)))
	if techExt[strings.ToLower(path.Ext(doc))] || strings.EqualFold(path.Base(doc), "dockerfile") {
		tech += 10
	}
	kind := Business // prose with no technical signal is business
	if tech > biz*1.1 && tech >= 2 {
		kind = Technical
	}
	return Class{Kind: kind, Type: guessType(kind, low)}, tech-biz >= 3 || biz-tech >= 3
}

// guessType picks a type within a kind from a section's lower-case text.
func guessType(kind, low string) string {
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(low, w) {
				return true
			}
		}
		return false
	}
	if kind == Technical {
		switch {
		case reHTTP.MatchString(low) || has("endpoint", "api ", "apis", "request body", "response body", "graphql", "grpc", "webhook"):
			return "api"
		case has("troubleshoot", "symptom", "fails with", "error:", "exception", "workaround", "if it fails", "known issue"):
			return "troubleshooting"
		case reSteps.MatchString(low) && has("```", "run ", "command", "deploy", "restart", "install"):
			return "runbook"
		case has("schema", "column", "table ", "field ", "fields", "data model", "foreign key", "primary key"):
			return "data-model"
		case has("environment variable", "setting", "config", "default value", ".yaml", ".yml", "feature flag"):
			return "config"
		case has("integrat", "upstream", "downstream", "message queue", "kafka", "sftp", "inbound", "outbound"):
			return "integration"
		case has("convention", "naming", "style guide", "always use", "never use", "lint"):
			return "convention"
		case has("service", "module", "component", "job ", "worker", "microservice"):
			return "component"
		}
		return "reference"
	}
	switch {
	case reMust.MatchString(low):
		return "rule"
	case reMetric.MatchString(low):
		return "metric"
	case reDecision.MatchString(low):
		return "decision"
	case reRole.MatchString(low):
		return "role"
	case reSteps.MatchString(low) && has("step", "then", "submit", "approve", "review", "send"):
		return "process"
	case has("glossary", "| term", "terms and"):
		return "glossary"
	}
	return "concept"
}
