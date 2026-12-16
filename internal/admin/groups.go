package admin

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"

	"static-share/internal/store"
)

const (
	groupsFile   = "admin/groups.json"
	maxGroupName = 40
)

// group is a set of sites in the owner's list. A site is in one group or in none. Visitors never
// notice groups, so they are kept apart from the sites.
type group struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Sites []string `json:"sites"`
}

type groups struct {
	root *os.Root
	mu   sync.Mutex
}

func (g *groups) list() ([]group, error) {
	all := []group{}
	b, err := g.root.ReadFile(groupsFile)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	return all, json.Unmarshal(b, &all)
}

// change edits the groups and saves them. An edit that fails changes nothing.
func (g *groups) change(edit func(all []group) ([]group, error)) ([]group, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	all, err := g.list()
	if err != nil {
		return nil, err
	}
	if all, err = edit(all); err != nil {
		return nil, err
	}
	b, err := json.Marshal(all)
	if err != nil {
		return nil, err
	}
	return all, store.WriteFile(g.root, groupsFile, b)
}

// takeOut removes sites from every group.
func takeOut(all []group, sites ...string) {
	for i := range all {
		all[i].Sites = slices.DeleteFunc(all[i].Sites, func(id string) bool { return slices.Contains(sites, id) })
	}
}

// forget removes a deleted site.
func (g *groups) forget(site string) error {
	_, err := g.change(func(all []group) ([]group, error) {
		takeOut(all, site)
		return all, nil
	})
	return err
}

// groupName checks a name. Two groups with one name could not be told apart.
func groupName(all []group, id, name string) (string, error) {
	name = cleanText(name, maxGroupName)
	if name == "" {
		return "", problem("name.needed")
	}
	if slices.ContainsFunc(all, func(g group) bool { return g.ID != id && strings.EqualFold(g.Name, name) }) {
		return "", problem("group.taken")
	}
	return name, nil
}

// known keeps the sites that exist, each once.
func (h *Handler) known(sites []string) []string {
	out := []string{}
	for _, id := range sites {
		if _, err := h.sites.Get(id); err == nil && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func (h *Handler) replyGroups(w http.ResponseWriter, r *http.Request, id string, all []group, err error) {
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, map[string]any{"id": id, "groups": all})
}

func (h *Handler) createGroup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string
		Sites []string
	}
	if err := readJSON(w, r, &in); err != nil {
		h.failed(w, r, err)
		return
	}
	id := store.NewID()
	all, err := h.groups.change(func(all []group) ([]group, error) {
		name, err := groupName(all, "", in.Name)
		if err != nil {
			return nil, err
		}
		sites := h.known(in.Sites)
		takeOut(all, sites...)
		return append(all, group{id, name, sites}), nil
	})
	h.replyGroups(w, r, id, all, err)
}

// changeGroup sets the name and which sites are in the group.
func (h *Handler) changeGroup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name  string
		Sites []string
	}
	if err := readJSON(w, r, &in); err != nil {
		h.failed(w, r, err)
		return
	}
	id := r.PathValue("id")
	all, err := h.groups.change(func(all []group) ([]group, error) {
		i := slices.IndexFunc(all, func(g group) bool { return g.ID == id })
		if i < 0 {
			return nil, store.ErrNotFound
		}
		name, err := groupName(all, id, in.Name)
		if err != nil {
			return nil, err
		}
		sites := h.known(in.Sites)
		takeOut(all, sites...)
		all[i].Name, all[i].Sites = name, sites
		return all, nil
	})
	h.replyGroups(w, r, id, all, err)
}

// deleteGroup removes the group. Its sites stay.
func (h *Handler) deleteGroup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	all, err := h.groups.change(func(all []group) ([]group, error) {
		i := slices.IndexFunc(all, func(g group) bool { return g.ID == id })
		if i < 0 {
			return nil, store.ErrNotFound
		}
		return slices.Delete(all, i, i+1), nil
	})
	h.replyGroups(w, r, id, all, err)
}

// moveSite puts a site in a group, or in none.
func (h *Handler) moveSite(w http.ResponseWriter, r *http.Request) {
	var in struct{ Group string }
	id := r.PathValue("id")
	_, err := h.sites.Get(id)
	if err == nil {
		err = readJSON(w, r, &in)
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	all, err := h.groups.change(func(all []group) ([]group, error) {
		takeOut(all, id)
		if in.Group == "" {
			return all, nil
		}
		i := slices.IndexFunc(all, func(g group) bool { return g.ID == in.Group })
		if i < 0 {
			return nil, store.ErrNotFound
		}
		all[i].Sites = append(all[i].Sites, id)
		return all, nil
	})
	h.replyGroups(w, r, in.Group, all, err)
}
