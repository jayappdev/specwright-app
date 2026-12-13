package core

// The Hub's side of the results service (results.go): the methods the app
// binds and the ones other Hub code uses, which hand over to h.results.

func (h *Hub) Digest(id string) (RunDigest, error)       { return h.results.Digest(id) }
func (h *Hub) Thread(id string) ([]RunDigest, error)     { return h.results.Thread(id) }
func (h *Hub) Results(id string) (RunResults, error)     { return h.results.Results(id) }
func (h *Hub) WriteRunResults(id string) error           { return h.results.WriteRunResults(id) }
func (h *Hub) RecentRuns(limit int) ([]RunDigest, error) { return h.results.RecentRuns(limit) }

// continuationContext is the context a prompt continuing from parents starts with.
func (h *Hub) continuationContext(parents []string) (string, error) {
	return h.results.continuationContext(parents)
}

// writeRunFile writes one file into a run's results folder (flow runs).
func (h *Hub) writeRunFile(rel, content string) (string, error) {
	return h.results.writeRunFile(rel, content)
}
