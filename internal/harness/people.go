package harness

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"workflowstudio/internal/apphome"
	"workflowstudio/internal/fsutil"
)

// Person is someone who can be responsible for a step or approve it.
type Person struct {
	Name  string   `json:"name"`
	Email string   `json:"email,omitempty"`
	Roles []string `json:"roles,omitempty"` // persona ids: product-owner, architect…
}

// PeopleFile is the project's list of people (.codegen/people.json).
func PeopleFile(root string) string { return apphome.ProjectDir(root, "people.json") }

// LoadPeople reads the project's people (none when there is no file).
func LoadPeople(root string) ([]Person, error) {
	b, err := os.ReadFile(PeopleFile(root))
	if errors.Is(err, os.ErrNotExist) {
		return []Person{}, nil
	}
	if err != nil {
		return nil, err
	}
	var ps []Person
	if err := json.Unmarshal(b, &ps); err != nil {
		return nil, errors.New(apphome.ProjectDirName + "/people.json is not valid JSON: " + err.Error())
	}
	for i := range ps {
		for j, r := range ps[i].Roles {
			ps[i].Roles[j] = CurrentID(r)
		}
	}
	return ps, nil
}

// SavePeople writes the project's people, sorted by name, each name once.
func SavePeople(root string, ps []Person) error {
	clean, err := cleanPeople(ps)
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(clean, "", "  ")
	p := PeopleFile(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(p, append(b, '\n'), 0o644)
}

func cleanPeople(ps []Person) ([]Person, error) {
	out := []Person{}
	seen := map[string]bool{}
	for _, p := range ps {
		p.Name, p.Email = strings.Join(strings.Fields(p.Name), " "), strings.TrimSpace(p.Email)
		if p.Name == "" {
			continue
		}
		k := strings.ToLower(p.Name)
		if seen[k] {
			return nil, errors.New(p.Name + " is listed twice")
		}
		seen[k] = true
		var roles []string
		for _, r := range p.Roles {
			if RoleName(r) != "" && !slices.Contains(roles, r) {
				roles = append(roles, r)
			}
		}
		p.Roles = roles
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// AddPerson adds a person, or the role to someone already listed (by name,
// case ignored). It gives the list and the name as listed.
func AddPerson(ps []Person, name, role string) ([]Person, string) {
	name = strings.Join(strings.Fields(name), " ")
	for i := range ps {
		if strings.EqualFold(ps[i].Name, name) {
			if role != "" && !slices.Contains(ps[i].Roles, role) {
				ps[i].Roles = append(ps[i].Roles, role)
			}
			return ps, ps[i].Name
		}
	}
	p := Person{Name: name}
	if role != "" {
		p.Roles = []string{role}
	}
	return append(ps, p), name
}
