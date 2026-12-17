package admin

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/url"
	"path"
	"strings"
	"unicode"

	"static-share/internal/auth"
	"static-share/internal/check"
	"static-share/internal/store"
	"static-share/internal/web"
	"static-share/internal/words"
)

const maxName = 100

// receiveUpload takes the file of a new site. The owner can fill in the rest while it arrives, so
// the details come when it is published.
func (h *Handler) receiveUpload(w http.ResponseWriter, r *http.Request) {
	form, up, err := h.receive(w, r)
	if err == nil {
		up.FileName = cleanName(form.Get("file-name"))
		err = h.uploads.check(up)
	}
	if err != nil {
		if up != nil {
			h.uploads.remove(up.ID)
		}
		h.failed(w, r, err)
		return
	}
	var size int64
	count := 0
	if files, err := h.uploads.root.OpenRoot(up.files()); err == nil {
		eachFile(files.FS(), func(_ string, n int64) { size += n; count++ })
		files.Close()
	}
	reply(w, map[string]any{"id": up.ID, "name": up.FileName, "size": size, "count": count, "preview": h.previewURL(up.ID, true)})
}

func (h *Handler) replace(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	_, up, err := h.receive(w, r)
	if err == nil {
		up.SiteID, up.Name, up.Version = site.ID, site.Name, site.Version
	}
	h.checkUpload(w, r, up, err)
}

// receive reads the upload form. The file goes straight to disk.
func (h *Handler) receive(w http.ResponseWriter, r *http.Request) (formValues, *upload, error) {
	form := formValues{}
	tooLarge := problem("upload.tooLarge", "mb", h.cfg.MaxUpload>>20)
	if r.ContentLength > h.cfg.MaxUpload+1<<20 {
		return form, nil, tooLarge
	}
	if !h.uploads.room(h.cfg.MaxUpload) {
		return form, nil, problem("error.diskFull")
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUpload+1<<20)
	parts, err := r.MultipartReader()
	if err != nil {
		return form, nil, problem("upload.none")
	}
	up, err := h.uploads.begin()
	if err != nil {
		return form, nil, err
	}
	got := false
	var refused, own userError
	for {
		var part *multipart.Part
		if part, err = parts.NextPart(); err != nil {
			break
		}
		if part.FormName() == "file" && part.FileName() != "" && !got {
			got = true
			name := part.FileName()
			form["file-name"] = []string{strings.TrimSuffix(path.Base(name), path.Ext(name))}
			if err = h.uploads.receive(up, part, name); errors.As(err, &refused) {
				err = nil // keep reading, so the form can show what the owner typed
			}
		} else if len(form) < 20 {
			var b []byte
			b, err = io.ReadAll(io.LimitReader(part, 4<<10))
			form[part.FormName()] = []string{string(b)}
		}
		if err != nil {
			break
		}
	}
	var limit *http.MaxBytesError
	switch {
	case errors.As(err, &limit):
		err = tooLarge
	case err == io.EOF && !got:
		err = problem("upload.none")
	case err == io.EOF && refused != "":
		err = refused
	case err == io.EOF:
		err = nil
	case errors.As(err, &own):
	case errors.Is(err, io.ErrUnexpectedEOF):
		err = problem("upload.interrupted")
	}
	return form, up, err
}

type formValues map[string][]string

func (f formValues) Get(name string) string {
	if v := f[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

// checkUpload looks for problems. Without any, the files go live at once. It answers the request,
// also when receiving the files already failed with err.
func (h *Handler) checkUpload(w http.ResponseWriter, r *http.Request, up *upload, err error) {
	if err == nil {
		err = h.uploads.check(up)
	}
	switch {
	case err != nil:
	case len(up.Report.Problems) > 0:
		reply(w, map[string]string{"upload": up.ID})
		return
	case up.Recheck:
		h.uploads.remove(up.ID)
		reply(w, nil)
		return
	default:
		var site *store.Site
		if site, err = h.publish(up); err == nil {
			reply(w, map[string]any{"site": h.siteJSON(site)})
			return
		}
	}
	if up != nil {
		h.uploads.remove(up.ID)
	}
	h.failed(w, r, err)
}

// publish moves the files into place.
func (h *Handler) publish(up *upload) (*store.Site, error) {
	if up.SiteID != "" {
		site, err := h.sites.Replace(up.SiteID, up.files(), up.Version, h.made.take(up.ID))
		if errors.Is(err, store.ErrChanged) && !up.Draft { // a draft can hold hours of work, so it stays
			h.uploads.remove(up.ID)
			return nil, problem("check.newer")
		}
		if err != nil {
			return nil, err
		}
		h.made.forget(site)
		h.uploads.remove(up.ID)
		h.icons.find(up.SiteID)
		return site, nil
	}
	site, err := h.sites.Create(up.ID, up.Name, up.Gate, up.files(), h.made.take(up.ID))
	if err != nil {
		return nil, err
	}
	h.uploads.remove(up.ID)
	h.icons.find(site.ID)
	if up.Alias != "" {
		// The site is live by now, so a failure here must not look as if nothing happened. The
		// owner sees the link without the readable name.
		if err := h.sites.SetAlias(site.ID, up.Alias, ""); err != nil {
			slog.Warn("could not set an alias", "site", site.ID, "error", web.Cause(err))
		}
	}
	return h.sites.Get(site.ID)
}

// uploadAction runs one of the choices on the Check page. The lock keeps a double click from
// publishing twice.
func (h *Handler) uploadAction(w http.ResponseWriter, r *http.Request, action func(*upload) (any, error)) {
	h.uploads.mu.Lock()
	defer h.uploads.mu.Unlock()
	up, err := h.uploads.get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	out, err := action(up)
	if errors.Is(err, store.ErrNotFound) { // the site was deleted while its new files waited
		h.uploads.remove(up.ID)
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, out)
}

// uploadJSON is what the Check page shows.
type uploadJSON struct {
	ID      string          `json:"id"`
	SiteID  string          `json:"siteId,omitempty"`
	Name    string          `json:"name"`
	Letter  string          `json:"letter"`
	Tone    int             `json:"tone"`
	Fixed   bool            `json:"fixed"`
	Changes []check.Change  `json:"changes"`
	Changed int             `json:"changed"`
	Fixable []check.Problem `json:"fixable"` // links that can be fixed for the owner
	Script  []check.Problem `json:"script"`  // the same in JavaScript, where they cannot
	Missing []check.Problem `json:"missing"`
	More    bool            `json:"more"` // there are more than these
	ForAI   string          `json:"forAI"`
}

func uploadView(up *upload) uploadJSON {
	const shown = 50
	v := uploadJSON{
		ID: up.ID, SiteID: up.SiteID, Name: up.Name, Fixed: up.Fixed, Changed: up.Changed, ForAI: up.Report.ForAI(),
		Changes: up.Changes[:min(len(up.Changes), shown)], More: up.Report.More > 0,
		Fixable: []check.Problem{}, Script: []check.Problem{}, Missing: []check.Problem{},
	}
	v.Letter, v.Tone = tile(up.Name, up.owner())
	for _, p := range up.Report.Problems {
		list := &v.Script
		switch {
		case p.Kind == check.Missing:
			list = &v.Missing
		case p.Fixable:
			list = &v.Fixable
		}
		if len(*list) == shown {
			v.More = true
			continue
		}
		*list = append(*list, p)
	}
	return v
}

func (h *Handler) showUpload(w http.ResponseWriter, r *http.Request) {
	up, err := h.uploads.get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, uploadView(up))
}

func (h *Handler) fixUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadAction(w, r, func(up *upload) (any, error) {
		if !h.uploads.room(0) { // the fix needs a copy of the files
			return nil, problem("error.diskFull")
		}
		err := h.uploads.fix(up)
		return uploadView(up), err
	})
}

// publishUpload puts an upload live. For a new site the request has its details. If the files have
// problems, the owner sees them first.
func (h *Handler) publishUpload(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, Alias *string
		Gate        json.RawMessage
		Anyway      bool
	}
	if err := readJSON(w, r, &in); err != nil {
		h.failed(w, r, err)
		return
	}
	h.uploadAction(w, r, func(up *upload) (any, error) {
		if up.SiteID == "" && in.Name != nil {
			up.Name = cleanName(cmp.Or(strings.TrimSpace(*in.Name), up.FileName, words.T("new.unnamed")))
			if in.Alias != nil {
				up.Alias = cleanAlias(*in.Alias)
			}
			if err := h.aliasFree(up.Alias); err != nil {
				return nil, err
			}
			var err error
			if up.Gate, err = readGate(in.Gate, nil); err != nil {
				return nil, err
			}
			if err := h.uploads.write(up); err != nil {
				return nil, err
			}
		}
		if up.Name == "" {
			return nil, problem("error.unclear")
		}
		if len(up.Report.Problems) > 0 && !in.Anyway {
			return map[string]string{"upload": up.ID}, nil
		}
		site, err := h.publish(up)
		if err != nil {
			return nil, err
		}
		return map[string]any{"site": h.siteJSON(site)}, nil
	})
}

func (h *Handler) discardUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadAction(w, r, func(up *upload) (any, error) {
		h.uploads.remove(up.ID)
		return nil, nil
	})
}

// recheck checks a live site, using a copy of its files.
func (h *Handler) recheck(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	if !h.uploads.room(0) {
		h.failed(w, r, problem("error.diskFull"))
		return
	}
	up, err := h.uploads.begin()
	if err == nil {
		up.SiteID, up.Name, up.Recheck, up.Version = site.ID, site.Name, true, site.Version
		err = store.CopyTree(h.uploads.root, h.sites.FilesPath(site), up.files())
	}
	h.checkUpload(w, r, up, err)
}

// undo goes back to the files from before the last change.
func (h *Handler) undo(w http.ResponseWriter, r *http.Request) {
	var in struct{ Version string }
	id := r.PathValue("id")
	err := readJSON(w, r, &in)
	if err == nil {
		_, err = h.sites.Undo(id, in.Version)
	}
	if errors.Is(err, store.ErrChanged) {
		err = problem("files.tooLate")
	}
	if err == nil {
		h.icons.find(id)
	}
	h.replySite(w, r, id, err)
}

// download sends the site's files as a ZIP.
func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	files, err := h.sites.Files(site)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	defer files.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", attachment(site.Name+".zip"))
	archive := zip.NewWriter(w)
	if err := errors.Join(archive.AddFS(files.FS()), archive.Close()); err != nil {
		slog.Error("could not send a site's files", "site", site.ID, "error", web.Cause(err))
		panic(http.ErrAbortHandler) // so the browser does not keep half a file
	}
}

// attachment names a download. A name can hold characters that are not allowed in a header or in a
// file name.
func attachment(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) || unicode.IsControl(r) {
			return '-'
		}
		return r
	}, name)
	plain := strings.Map(func(r rune) rune {
		if r > '~' {
			return '_'
		}
		return r
	}, name)
	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, plain, strings.ReplaceAll(url.QueryEscape(name), "+", "%20"))
}

// changeSite saves what the request holds: the name, the readable link, who can open the site, or
// whether it is on.
func (h *Handler) changeSite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Name     *string
		Alias    *string
		MoveFrom string // the site that loses the alias, when the owner said so
		Live     *bool
		Gate     json.RawMessage
	}
	site, err := h.sites.Get(id)
	if err == nil {
		err = readJSON(w, r, &in)
	}
	if err == nil && in.Name != nil {
		if name := cleanName(*in.Name); name == "" {
			err = problem("name.needed")
		} else {
			err = h.sites.SetName(id, name)
		}
	}
	if err == nil && in.Alias != nil {
		alias := cleanAlias(*in.Alias)
		err = h.sites.SetAlias(id, alias, in.MoveFrom)
		var taken *store.AliasTakenError
		if errors.As(err, &taken) {
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": problem("link.taken", "name", taken.Site.Name), "alias": alias,
				"owner": map[string]string{"id": taken.Site.ID, "name": taken.Site.Name},
			})
			return
		}
		if errors.Is(err, store.ErrBadAlias) {
			err = problem("link.bad")
		}
	}
	if err == nil && in.Gate != nil {
		var gate *store.Gate
		if gate, err = readGate(in.Gate, site.Gate); err == nil {
			err = h.sites.SetGate(id, gate)
		}
	}
	if err == nil && in.Live != nil {
		err = h.sites.SetEnabled(id, *in.Live)
	}
	h.replySite(w, r, id, err)
}

// replySite answers with the site after a change.
func (h *Handler) replySite(w http.ResponseWriter, r *http.Request, id string, err error) {
	var site *store.Site
	if err == nil {
		site, err = h.sites.Get(id)
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, map[string]any{"site": h.siteJSON(site)})
}

func (h *Handler) newLink(w http.ResponseWriter, r *http.Request) {
	var in struct{ DropAlias bool }
	err := readJSON(w, r, &in)
	if err == nil {
		_, err = h.sites.NewLink(r.PathValue("id"), in.DropAlias)
	}
	h.replySite(w, r, r.PathValue("id"), err)
}

// newRound lets everyone answer again who had to wait after too many wrong answers.
func (h *Handler) newRound(w http.ResponseWriter, r *http.Request) {
	h.replySite(w, r, r.PathValue("id"), h.sites.NewRound(r.PathValue("id")))
}

func (h *Handler) deleteSite(w http.ResponseWriter, r *http.Request) {
	if err := h.sites.Delete(r.PathValue("id")); err != nil {
		h.failed(w, r, err)
		return
	}
	h.icons.remove(r.PathValue("id"))
	h.made.remove(r.PathValue("id"))
	_ = h.opens.Remove(r.PathValue("id") + ".json") // if that fails, it is tidied up later
	if err := h.groups.forget(r.PathValue("id")); err != nil {
		slog.Error("could not take a site out of its group", "error", web.Cause(err))
	}
	reply(w, nil)
}

// readGate reads who can open a site. It returns nil for anyone with the link. Without a new
// password or answer the one in old stays.
func readGate(data []byte, old *store.Gate) (*store.Gate, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var in *struct {
		Kind, Question, Secret, From string
		Exact                        bool // for a question
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, problem("error.unclear")
	}
	if in == nil {
		return nil, nil
	}
	gate := &store.Gate{From: cleanText(in.From, 60), Exact: in.Exact || in.Kind == "password"}
	answer := auth.CleanAnswer(in.Secret, gate.Exact)
	needed := "gate.passwordNeeded"
	switch in.Kind {
	case "password":
		gate.Prompt = store.PasswordPrompt
	case "question":
		gate.Prompt, needed = cleanText(in.Question, 200), "gate.answerNeeded"
		if gate.Prompt == "" {
			return nil, problem("gate.questionNeeded")
		}
		if gate.Prompt == store.PasswordPrompt { // it would look like a password from here on
			gate.Prompt += "?"
		}
	default:
		return nil, problem("error.unclear")
	}
	wasPassword := old != nil && old.Prompt == store.PasswordPrompt
	switch {
	case answer == "" && old != nil && wasPassword == (in.Kind == "password"):
		// Only its hash is known, so how it is compared cannot change without typing it again.
		if !wasPassword && gate.Exact != old.Exact {
			return nil, problem("gate.answerAgain")
		}
		gate.AnswerHash, gate.Exact = old.AnswerHash, old.Exact
		return gate, nil
	case answer == "":
		return nil, problem(needed)
	case len([]rune(answer)) > 200:
		return nil, problem("gate.tooLong")
	}
	var err error
	gate.AnswerHash, err = auth.Hash(answer)
	return gate, err
}

func (h *Handler) aliasFree(alias string) error {
	if alias == "" {
		return nil
	}
	if !store.ValidAlias(alias) {
		return problem("link.bad")
	}
	site, err := h.sites.ByAlias(alias)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return problem("link.taken", "name", site.Name)
}

func cleanName(s string) string { return cleanText(s, maxName) }

// cleanText removes line breaks and other control characters, and limits the length.
func cleanText(s string, limit int) string {
	s = strings.Join(strings.FieldsFunc(strings.ToValidUTF8(s, ""), func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}), " ")
	if r := []rune(s); len(r) > limit {
		s = string(r[:limit])
	}
	return s
}

// cleanAlias accepts what people type: capitals, and spaces between words.
func cleanAlias(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "-")) }
