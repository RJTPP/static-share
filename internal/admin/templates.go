package admin

import (
	"archive/zip"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/text/unicode/norm"

	"static-share/internal/store"
	"static-share/internal/templates"
	"static-share/internal/web"
)

const (
	templatesDir    = "admin/templates"
	maxTemplate     = 20 << 20 // with its pictures
	maxTemplateText = 2 << 20  // all that is not a picture
	maxTemplateName = 60
)

// ownTemplates keeps the templates that the owner added. Each is a folder with the same files as a
// ZIP of a template:
//
//	admin/templates/<id>/template.json, index.html, style.css, page.js, pictures
//	admin/templates/.new-<id>/            a new version that is not saved yet
//	admin/templates/.old-<id>/            the one before, while a change is being saved
type ownTemplates struct {
	root *os.Root
	mu   sync.Mutex
}

const (
	pendingTemplate = ".new-"
	backupTemplate  = ".old-" // the template before a change, until the new one is in place
)

var (
	templateID = regexp.MustCompile(`^[0-9a-f]{16}$`)
	plainName  = regexp.MustCompile(`^[\w-][\w.-]*(/[\w-][\w.-]*)*$`)
)

// ownTemplate is a template of the owner's with the names of its pictures.
type ownTemplate struct {
	templates.Template
	Pictures []string `json:"pictures"`
}

// templateInfo is template.json.
type templateInfo struct {
	Name   string          `json:"name"`
	About  string          `json:"about"`
	Uses   []string        `json:"uses"`
	Styles [][2]string     `json:"styles"`
	Groups json.RawMessage `json:"groups"`
}

func isPicture(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".svg", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".avif":
		return true
	}
	return false
}

func (o *ownTemplates) read(id string) (*ownTemplate, error) {
	if !templateID.MatchString(strings.TrimPrefix(id, pendingTemplate)) {
		return nil, store.ErrNotFound
	}
	files, err := o.root.OpenRoot(path.Join(templatesDir, id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer files.Close()
	b, err := files.ReadFile("template.json")
	if err != nil {
		return nil, err
	}
	var info templateInfo
	if err := json.Unmarshal(b, &info); err != nil {
		return nil, err
	}
	t := &ownTemplate{Template: templates.Template{
		ID: id, Name: info.Name, About: info.About, Kind: "own", Uses: info.Uses, Styles: info.Styles, Groups: info.Groups, Extra: map[string]string{},
	}, Pictures: []string{}}
	if t.Uses == nil {
		t.Uses = []string{}
	}
	err = fs.WalkDir(files.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || name == "template.json" {
			return err
		}
		if isPicture(name) {
			t.Pictures = append(t.Pictures, name)
			return nil
		}
		b, err := files.ReadFile(name)
		switch name {
		case "index.html":
			t.Page = string(b)
		case "style.css":
			t.CSS = string(b)
		case "page.js":
			t.JS = string(b)
		default:
			t.Extra[name] = string(b)
		}
		return err
	})
	return t, err
}

// list returns the owner's templates, the newest first. One that cannot be read is left out.
func (o *ownTemplates) list() []*ownTemplate {
	entries, err := fs.ReadDir(o.root.FS(), templatesDir)
	if err != nil {
		return nil // there are none yet
	}
	type dated struct {
		t  *ownTemplate
		at time.Time
	}
	var all []dated
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		t, err := o.read(e.Name())
		if err != nil {
			slog.Error("could not read a template", "template", e.Name(), "error", web.Cause(err))
			continue
		}
		at := time.Time{}
		if info, err := o.root.Stat(path.Join(templatesDir, e.Name(), "added")); err == nil {
			at = info.ModTime()
		}
		delete(t.Extra, "added")
		all = append(all, dated{t, at})
	}
	slices.SortFunc(all, func(a, b dated) int { return cmp.Or(b.at.Compare(a.at), cmp.Compare(a.t.ID, b.t.ID)) })
	out := make([]*ownTemplate, len(all))
	for i, d := range all {
		out[i] = d.t
	}
	return out
}

// tidy removes new versions that nobody saved, and what a stop in the middle left behind.
func (o *ownTemplates) tidy(starting bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	entries, _ := fs.ReadDir(o.root.FS(), templatesDir)
	for _, e := range entries {
		if id, isBackup := strings.CutPrefix(e.Name(), backupTemplate); isBackup {
			if _, err := o.root.Stat(path.Join(templatesDir, id)); errors.Is(err, fs.ErrNotExist) { // the change did not finish
				if err := o.root.Rename(path.Join(templatesDir, e.Name()), path.Join(templatesDir, id)); err != nil {
					slog.Error("could not bring back a template", "template", id, "error", web.Cause(err))
				}
				continue
			}
		}
		info, err := e.Info()
		if strings.HasPrefix(e.Name(), ".") && (starting || err == nil && time.Since(info.ModTime()) > uploadLife) {
			if err := o.root.RemoveAll(path.Join(templatesDir, e.Name())); err != nil {
				slog.Error("could not tidy up the templates", "error", web.Cause(err))
			}
		}
	}
}

var questionTypes = map[string]bool{"text": true, "long": true, "date": true, "time": true, "list": true, "choice": true, "photo": true,
	"place": true, "phone": true, "url": true, "email": true, "rows": true}

// checkTemplate makes sure that the browser app can show a template. The editor finds mistakes
// earlier and says more about them.
func checkTemplate(info *templateInfo) error {
	info.Name, info.About = cleanText(info.Name, maxTemplateName), cleanText(info.About, 120)
	if info.Name == "" {
		return problem("name.needed")
	}
	for _, name := range info.Uses {
		if _, ok := templates.Shared[name]; !ok || name == "base" {
			return problem("template.badPart", "name", name)
		}
	}
	for _, s := range info.Styles {
		if !regexp.MustCompile(`^[a-z][a-z0-9-]*$`).MatchString(s[0]) || s[1] == "" {
			return problem("template.badStyle")
		}
	}
	if len(info.Styles) == 0 {
		return problem("template.noStyle")
	}
	var groups []struct {
		Name      string
		Questions []struct {
			Key, Label, Type, Item string
			Max                    float64
			Sample                 any
			Cols                   []struct{ Key, Label, Type string }
			Options                [][2]string
		}
	}
	if err := json.Unmarshal(info.Groups, &groups); err != nil || len(groups) == 0 {
		return problem("template.noQuestions")
	}
	for _, g := range groups {
		if g.Name == "" || len(g.Questions) == 0 {
			return problem("template.badGroup")
		}
		for _, q := range g.Questions {
			switch {
			case q.Key == "":
				return problem("template.noKey", "name", g.Name)
			case !questionTypes[q.Type]:
				return problem("template.badType", "type", q.Type)
			case q.Type == "rows" && (len(q.Cols) == 0 || q.Item == ""):
				return problem("template.badRows", "key", q.Key)
			case q.Type == "choice" && len(q.Options) == 0:
				return problem("template.badChoice", "key", q.Key)
			}
			if rows, ok := q.Sample.([]any); ok && slices.ContainsFunc(rows, func(row any) bool { _, ok := row.(map[string]any); return !ok }) {
				return problem("template.badRows", "key", q.Key)
			}
			for _, c := range q.Cols {
				if c.Key == "" || !questionTypes[c.Type] || c.Type == "rows" || c.Type == "choice" {
					return problem("template.badRows", "key", q.Key)
				}
			}
		}
	}
	return nil
}

var marks = regexp.MustCompile(`\{\{([#^/])([\w.]+)\}\}`)

// checkMarks makes sure that every part of a text that is shown only sometimes is closed. Filling in
// a long text with open parts would keep the browser busy for a long time.
func checkMarks(text string) error {
	var open []string
	for _, m := range marks.FindAllStringSubmatch(text, -1) {
		kind, name := m[1], m[2]
		switch {
		case kind != "/" && slices.Contains(open, name):
			return problem("template.notClosed", "name", name)
		case kind != "/":
			open = append(open, name)
		case len(open) == 0 || open[len(open)-1] != name:
			return problem("template.notOpen", "name", name)
		default:
			open = open[:len(open)-1]
		}
		if len(open) > 10 {
			return problem("template.noFit")
		}
	}
	if len(open) > 0 {
		return problem("template.notClosed", "name", open[len(open)-1])
	}
	return nil
}

// put writes a whole template to a new folder.
func (o *ownTemplates) put(dir string, t *templates.Template) error {
	if err := o.root.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := json.MarshalIndent(templateInfo{t.Name, t.About, t.Uses, t.Styles, t.Groups}, "", "  ")
	if err != nil {
		return err
	}
	files := map[string]string{"template.json": string(info) + "\n", "index.html": t.Page, "style.css": t.CSS, "added": ""}
	if t.JS != "" {
		files["page.js"] = t.JS
	}
	for name, text := range t.Extra {
		files[name] = text
	}
	for name, text := range files {
		if err := store.WriteFile(o.root, path.Join(dir, name), []byte(text)); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) listTemplates(w http.ResponseWriter, r *http.Request) {
	all := []any{}
	for _, t := range h.templates.list() {
		all = append(all, t)
	}
	for _, t := range templates.Builtin {
		all = append(all, t)
	}
	drawings := []string{}
	if entries, err := fs.ReadDir(templates.Samples, "."); err == nil {
		for _, e := range entries {
			drawings = append(drawings, "samples/"+e.Name())
		}
	}
	reply(w, map[string]any{"shared": templates.Shared, "templates": all, "drawings": drawings})
}

// addTemplate takes the ZIP of a template. With ?pending it waits until the editor saves it.
func (h *Handler) addTemplate(w http.ResponseWriter, r *http.Request) {
	limit := min(h.cfg.MaxUpload, int64(maxTemplate))
	id := store.NewID()
	temp := path.Join(uploadsDir, "part-"+id)
	defer h.uploads.root.Remove(temp)
	name, err := h.receiveFile(w, r, temp, limit)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	dir := path.Join(templatesDir, pendingTemplate+id)
	done := false
	defer func() {
		if !done {
			_ = h.templates.root.RemoveAll(dir)
		}
	}()
	if err = h.templates.root.MkdirAll(templatesDir, 0o700); err == nil {
		err = h.unpackTemplate(temp, name, dir)
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	if r.URL.Query().Has("pending") {
		t, err := h.templates.read(pendingTemplate + id)
		if err != nil {
			h.failed(w, r, err)
			return
		}
		done = true
		reply(w, map[string]any{"from": id, "template": t})
		return
	}
	if err := h.templates.root.Rename(dir, path.Join(templatesDir, id)); err != nil {
		h.failed(w, r, err)
		return
	}
	done = true
	reply(w, map[string]string{"id": id})
}

// receiveFile stores the one file of a form.
func (h *Handler) receiveFile(w http.ResponseWriter, r *http.Request, temp string, limit int64) (string, error) {
	tooLarge := problem("upload.tooLarge", "mb", limit>>20)
	r.Body = http.MaxBytesReader(w, r.Body, limit+1<<20)
	parts, err := r.MultipartReader()
	if err != nil {
		return "", problem("upload.none")
	}
	part, err := parts.NextPart()
	if err != nil || part.FileName() == "" {
		return "", problem("upload.none")
	}
	f, err := h.uploads.root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(part, limit+1))
	err = errors.Join(err, f.Close())
	var large *http.MaxBytesError
	if n > limit || errors.As(err, &large) {
		return "", tooLarge
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return "", problem("upload.interrupted")
	}
	return part.FileName(), err
}

func (h *Handler) unpackTemplate(temp, name, dir string) error {
	root := h.templates.root
	if strings.ToLower(path.Ext(name)) != ".zip" {
		return problem("template.zip")
	}
	if err := unpack(root, temp, name, dir); err != nil {
		return err
	}
	files, err := root.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer files.Close()
	var total, text int64
	count := 0
	var odd string
	if err := eachFile(files.FS(), func(name string, size int64) {
		total, count = total+size, count+1
		if !isPicture(name) {
			text += size
		}
		// Other files are published under their names, so a name is kept to what is the same in an address.
		if name == "added" || !isPicture(name) && !plainName.MatchString(name) {
			odd = name
		}
	}); err != nil {
		return err
	}
	switch {
	case total > maxTemplate || count > 200:
		return problem("upload.tooLarge", "mb", maxTemplate>>20)
	case text > maxTemplateText:
		return problem("template.tooLong")
	case odd != "":
		return problem("template.badFile", "file", odd)
	}
	b, err := files.ReadFile("template.json")
	if err != nil {
		return problem("template.noInfo")
	}
	var info templateInfo
	if err := json.Unmarshal(b, &info); err != nil {
		return problem("template.badInfo")
	}
	if err := checkTemplate(&info); err != nil {
		return err
	}
	var wrong error
	err = eachFile(files.FS(), func(name string, _ int64) {
		if !isPicture(name) && wrong == nil {
			text, err := files.ReadFile(name)
			wrong = cmp.Or(err, checkMarks(string(text)))
		}
	})
	if err = cmp.Or(err, wrong); err != nil {
		return err
	}
	if b, err = json.MarshalIndent(info, "", "  "); err != nil {
		return err
	}
	return errors.Join(store.WriteFile(files, "template.json", b), store.WriteFile(files, "added", nil))
}

// saveTemplate keeps what the editor made: a new template, or a change to one. The pictures stay, or
// come from a new version that was uploaded in the editor.
func (h *Handler) saveTemplate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		templates.Template
		From string
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4*maxTemplateText)).Decode(&in); err != nil || len(in.Page)+len(in.CSS)+len(in.JS)+len(in.Groups) > maxTemplateText {
		h.failed(w, r, problem("template.tooLong"))
		return
	}
	info := templateInfo{in.Name, in.About, in.Uses, in.Styles, in.Groups}
	if err := checkTemplate(&info); err != nil {
		h.failed(w, r, err)
		return
	}
	if strings.TrimSpace(in.Page) == "" {
		h.failed(w, r, problem("edit.empty"))
		return
	}
	if err := checkMarks(in.Page); err != nil {
		h.failed(w, r, err)
		return
	}
	id := r.PathValue("id")
	err := h.templates.save(id, in.From, &in.Template, info)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, map[string]string{"id": in.ID})
}

func (o *ownTemplates) save(id, from string, t *templates.Template, info templateInfo) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	t.Name, t.About = info.Name, info.About
	old := ""
	if id != "" {
		if _, err := o.read(id); err != nil {
			return err
		}
		old = path.Join(templatesDir, id)
	}
	source := old // where the pictures and other files come from
	if from != "" {
		if _, err := o.read(pendingTemplate + from); err != nil {
			return err
		}
		source = path.Join(templatesDir, pendingTemplate+from)
	}
	t.ID = cmp.Or(id, store.NewID())
	work := path.Join(templatesDir, ".work-"+store.NewID())
	defer o.root.RemoveAll(work)
	if source != "" {
		if err := store.CopyTree(o.root, source, work); err != nil {
			return err
		}
	}
	for name := range t.Extra { // the editor does not change these, so the ones on the disk count
		delete(t.Extra, name)
	}
	if err := o.put(work, t); err != nil {
		return err
	}
	if t.JS == "" {
		_ = o.root.Remove(path.Join(work, "page.js"))
	}
	final := path.Join(templatesDir, t.ID)
	if old != "" { // it keeps its place in the list
		if at, err := o.root.Stat(path.Join(old, "added")); err == nil {
			_ = o.root.Chtimes(path.Join(work, "added"), at.ModTime(), at.ModTime())
		}
		backup := path.Join(templatesDir, backupTemplate+t.ID)
		if err := errors.Join(o.root.RemoveAll(backup), o.root.Rename(old, backup)); err != nil {
			return err
		}
		if err := o.root.Rename(work, final); err != nil {
			return errors.Join(err, o.root.Rename(backup, old)) // the next start tries this again
		}
		_ = o.root.RemoveAll(backup)
	} else if err := o.root.Rename(work, final); err != nil {
		return err
	}
	if from != "" {
		return o.root.RemoveAll(source)
	}
	return nil
}

// copyTemplate makes an own template out of any other.
func (h *Handler) copyTemplate(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if err := readJSON(w, r, &in); err != nil {
		h.failed(w, r, err)
		return
	}
	o, id, to := h.templates, r.PathValue("id"), store.NewID()
	o.mu.Lock()
	defer o.mu.Unlock()
	dir := path.Join(templatesDir, ".work-"+to)
	defer o.root.RemoveAll(dir)
	var t *templates.Template
	var err error
	if i := slices.IndexFunc(templates.Builtin, func(t templates.Template) bool { return t.ID == id }); i >= 0 {
		one := templates.Builtin[i]
		t = &one
	} else {
		var own *ownTemplate
		if own, err = o.read(id); err == nil && !strings.HasPrefix(id, ".") {
			t = &own.Template
			delete(t.Extra, "added")
			err = store.CopyTree(o.root, path.Join(templatesDir, id), dir)
		}
	}
	if err == nil && t == nil {
		err = store.ErrNotFound
	}
	if err == nil {
		t.Name = cmp.Or(cleanText(in.Name, maxTemplateName), t.Name)
		err = o.put(dir, t)
	}
	if err == nil {
		err = o.root.Rename(dir, path.Join(templatesDir, to))
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, map[string]string{"id": to})
}

// deleteTemplate removes an own template. Sites that were made with it have their own copy.
func (h *Handler) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h.templates.mu.Lock()
	defer h.templates.mu.Unlock()
	_, err := h.templates.root.Stat(path.Join(templatesDir, id))
	if !templateID.MatchString(id) || errors.Is(err, fs.ErrNotExist) {
		err = store.ErrNotFound
	}
	if err == nil {
		err = h.templates.root.RemoveAll(path.Join(templatesDir, id))
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	reply(w, nil)
}

// templatePicture sends an example picture of an own template.
func (h *Handler) templatePicture(w http.ResponseWriter, r *http.Request) {
	id, name := r.PathValue("id"), norm.NFC.String(r.PathValue("path"))
	if !templateID.MatchString(id) || !isPicture(name) {
		h.failed(w, r, store.ErrNotFound)
		return
	}
	files, err := h.templates.root.OpenRoot(path.Join(templatesDir, id))
	if errors.Is(err, fs.ErrNotExist) {
		err = store.ErrNotFound
	}
	if err == nil {
		defer files.Close()
		err = sendFile(w, files, name)
	}
	if err != nil {
		h.failed(w, r, err)
	}
}

// downloadTemplate sends any template as a ZIP that can be uploaded again.
func (h *Handler) downloadTemplate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var t *templates.Template
	var pictures []string
	var files *os.Root
	if i := slices.IndexFunc(templates.Builtin, func(t templates.Template) bool { return t.ID == id }); i >= 0 {
		t = &templates.Builtin[i]
	} else {
		own, err := h.templates.read(id)
		if err == nil {
			files, err = h.templates.root.OpenRoot(path.Join(templatesDir, id))
		}
		if err != nil {
			h.failed(w, r, err)
			return
		}
		defer files.Close()
		t, pictures = &own.Template, own.Pictures
	}
	info, err := json.MarshalIndent(templateInfo{t.Name, t.About, t.Uses, t.Styles, t.Groups}, "", "  ")
	if err != nil {
		h.failed(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", attachment(t.Name+".zip"))
	archive := zip.NewWriter(w)
	add := func(name string, from io.Reader) {
		f, createErr := archive.Create(name)
		if createErr == nil {
			_, createErr = io.Copy(f, from)
		}
		err = errors.Join(err, createErr)
	}
	texts := map[string]string{"template.json": string(info) + "\n", "index.html": t.Page, "style.css": t.CSS}
	if t.JS != "" {
		texts["page.js"] = t.JS
	}
	for name, text := range t.Extra {
		if name != "added" {
			texts[name] = text
		}
	}
	for name, text := range texts {
		add(name, strings.NewReader(text))
	}
	for _, name := range pictures {
		f, openErr := files.Open(name)
		if openErr != nil {
			err = errors.Join(err, openErr)
			continue
		}
		add(name, f)
		f.Close()
	}
	if err = errors.Join(err, archive.Close()); err != nil {
		slog.Error("could not send a template", "error", web.Cause(err))
		panic(http.ErrAbortHandler)
	}
}
