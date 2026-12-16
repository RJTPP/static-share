package admin

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"path"
	"strings"
	"unicode"

	"static-share/internal/auth"
	"static-share/internal/check"
	"static-share/internal/store"
)

const maxName = 100

func (h *Handler) listPage(w http.ResponseWriter, r *http.Request) {
	cards, err := h.cards.List()
	if err != nil {
		h.failed(w, r, err)
		return
	}
	views := make([]cardView, len(cards))
	for i, c := range cards {
		views[i] = h.view(c)
	}
	h.render(w, 200, "list", h.notice(r).with("Cards", views).with("Waiting", h.uploads.waiting()))
}

func (h *Handler) newPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, 200, "new", h.newView())
}

func (h *Handler) newView() view {
	return view{"MaxMB": h.cfg.MaxUpload >> 20, "Base": h.cfg.ShareURL.String() + "/s/", "Who": "anyone", "Question": ""}
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	form, up, err := h.receive(w, r)
	if err == nil {
		up.Name, up.Alias = cleanName(form.Get("name")), cleanAlias(form.Get("alias"))
		if up.Name == "" {
			up.Name = cleanName(form.Get("file-name"))
		}
		err = h.aliasFree(up.Alias)
	}
	if err == nil {
		up.Gate, err = readGate(form)
	}
	if err == nil {
		err = h.checkUpload(w, r, up)
	}
	v := h.newView().with("Form", form).with("Question", form.Get("question"))
	if who := form.Get("who"); who != "" {
		v["Who"] = who
	}
	h.uploadFailed(w, r, up, err, "new", v)
}

func (h *Handler) replace(w http.ResponseWriter, r *http.Request) {
	card, err := h.cards.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	_, up, err := h.receive(w, r)
	if err == nil {
		up.CardID, up.Name = card.ID, card.Name
		err = h.checkUpload(w, r, up)
	}
	h.uploadFailed(w, r, up, err, "card", h.cardView(card))
}

// receive reads the upload form. The file goes straight to disk.
func (h *Handler) receive(w http.ResponseWriter, r *http.Request) (formValues, *upload, error) {
	form := formValues{}
	tooLarge := userError(fmt.Sprintf("This file is too large. The limit is %d MB.", h.cfg.MaxUpload>>20))
	if r.ContentLength > h.cfg.MaxUpload+1<<20 {
		return form, nil, tooLarge
	}
	if !h.uploads.room(h.cfg.MaxUpload) {
		return form, nil, userError("The server is almost out of disk space. Delete cards you no longer need, or ask whoever runs the server.")
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.cfg.MaxUpload+1<<20)
	parts, err := r.MultipartReader()
	if err != nil {
		return form, nil, userError("Choose a file first.")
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
		err = userError("Choose a file first.")
	case err == io.EOF && refused != "":
		err = refused
	case err == io.EOF:
		err = nil
	case errors.As(err, &own):
	case errors.Is(err, io.ErrUnexpectedEOF):
		err = userError("The upload was interrupted. Try again.")
	}
	return form, up, err
}

// checkUpload looks for problems. Without any, the files go live at once.
func (h *Handler) checkUpload(w http.ResponseWriter, r *http.Request, up *upload) error {
	if err := h.uploads.check(up); err != nil {
		return err
	}
	if len(up.Report.Problems) > 0 {
		h.done(w, r, "/uploads/"+up.ID)
		return nil
	}
	if up.Recheck {
		h.uploads.remove(up.ID)
		h.done(w, r, "/cards/"+up.CardID+"?done=checked")
		return nil
	}
	location, err := h.publish(up)
	if err != nil {
		return err
	}
	h.done(w, r, location)
	return nil
}

// uploadFailed removes an upload that did not work and shows the form again.
func (h *Handler) uploadFailed(w http.ResponseWriter, r *http.Request, up *upload, err error, page string, v view) {
	if err == nil {
		return
	}
	if up != nil {
		h.uploads.remove(up.ID)
	}
	var own userError
	if errors.As(err, &own) && !wantsJSON(r) {
		h.render(w, http.StatusUnprocessableEntity, page, v.with("Error", own.Error()))
		return
	}
	h.failed(w, r, err)
}

// publish moves the files into place and returns the page to show next.
func (h *Handler) publish(up *upload) (string, error) {
	if up.CardID != "" {
		_, err := h.cards.Replace(up.CardID, up.files(), up.Version)
		if errors.Is(err, store.ErrChanged) {
			h.uploads.remove(up.ID)
			return "", userError("The card got new files after this check, so this fix was not published. Check the card again.")
		}
		if err != nil {
			return "", err
		}
		h.uploads.remove(up.ID)
		return "/cards/" + up.CardID + "?done=replaced", nil
	}
	card, err := h.cards.Create(up.Name, up.Gate, up.files())
	if err != nil {
		return "", err
	}
	h.uploads.remove(up.ID)
	if up.Alias != "" {
		// The card is live by now, so a failure here must not look as if nothing happened.
		if err := h.cards.SetAlias(card.ID, up.Alias, ""); err != nil {
			slog.Warn("could not set an alias", "card", card.ID, "error", err)
			return "/cards/" + card.ID + "?done=no-alias", nil
		}
	}
	return "/cards/" + card.ID + "?done=created", nil
}

// uploadAction runs one of the choices on the Check page. The lock keeps a double click from
// publishing twice.
func (h *Handler) uploadAction(w http.ResponseWriter, r *http.Request, action func(*upload) (string, error)) {
	h.uploads.mu.Lock()
	defer h.uploads.mu.Unlock()
	up, err := h.uploads.get(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		h.done(w, r, "/")
		return
	}
	location := ""
	if err == nil {
		location, err = action(up)
	}
	if errors.Is(err, store.ErrNotFound) { // the card was deleted while its new files waited
		h.uploads.remove(up.ID)
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	h.done(w, r, location)
}

func (h *Handler) uploadPage(w http.ResponseWriter, r *http.Request) {
	up, err := h.uploads.get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	var fixable, script, missing []check.Problem
	for _, p := range up.Report.Problems {
		switch {
		case p.Kind == check.Missing:
			missing = append(missing, p)
		case p.Fixable:
			fixable = append(fixable, p)
		default:
			script = append(script, p)
		}
	}
	const shown = 50
	first := func(p []check.Problem) []check.Problem { return p[:min(len(p), shown)] }
	h.render(w, 200, "check", view{
		"Upload": up, "Changes": up.Changes[:min(len(up.Changes), shown)],
		"Fixable": first(fixable), "Script": first(script), "Missing": first(missing),
		"Shown": shown, "ForAI": up.Report.ForAI(),
	})
}

func (h *Handler) fixUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadAction(w, r, func(up *upload) (string, error) { return "/uploads/" + up.ID, h.uploads.fix(up) })
}

func (h *Handler) publishUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadAction(w, r, h.publish)
}

func (h *Handler) cancelUpload(w http.ResponseWriter, r *http.Request) {
	h.uploadAction(w, r, func(up *upload) (string, error) {
		h.uploads.remove(up.ID)
		if up.CardID != "" {
			return "/cards/" + up.CardID + "?done=canceled", nil
		}
		return "/?done=canceled", nil
	})
}

// recheck checks a live card, using a copy of its files.
func (h *Handler) recheck(w http.ResponseWriter, r *http.Request) {
	card, err := h.cards.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	if !h.uploads.room(0) {
		h.failed(w, r, userError("The server is almost out of disk space. Delete cards you no longer need, or ask whoever runs the server."))
		return
	}
	files, err := h.cards.Files(card)
	if err != nil {
		h.failed(w, r, err)
		return
	}
	defer files.Close()
	up, err := h.uploads.begin()
	if err == nil {
		up.CardID, up.Name, up.Recheck, up.Version = card.ID, card.Name, true, card.Version
		err = h.uploads.copyFiles(files, up.files())
	}
	if err == nil {
		err = h.checkUpload(w, r, up)
	}
	h.uploadFailed(w, r, up, err, "card", h.cardView(card))
}

func (h *Handler) cardView(c *store.Card) view {
	who, question := "anyone", ""
	if c.Gate != nil && c.Gate.Prompt == store.PasswordPrompt {
		who = "password"
	} else if c.Gate != nil {
		who, question = "question", c.Gate.Prompt
	}
	return view{
		"Card": h.view(c), "MaxMB": h.cfg.MaxUpload >> 20, "Base": h.cfg.ShareURL.String() + "/s/",
		"Who": who, "Question": question,
	}
}

func (h *Handler) cardPage(w http.ResponseWriter, r *http.Request) {
	card, err := h.cards.Get(r.PathValue("id"))
	if err != nil {
		h.failed(w, r, err)
		return
	}
	v := h.cardView(card)
	for name, value := range h.notice(r) {
		v[name] = value
	}
	h.render(w, 200, "card", v)
}

// changeCard saves one of the card's settings. Each has its own small form.
func (h *Handler) changeCard(w http.ResponseWriter, r *http.Request) {
	id, form, done := r.PathValue("id"), h.form(w, r), "saved"
	extra := view{}
	var err error
	switch form.Get("change") {
	case "name":
		if name := cleanName(form.Get("name")); name == "" {
			err = userError("Give the card a name. Only you see it.")
		} else {
			err = h.cards.SetName(id, name)
		}
	case "alias":
		alias := cleanAlias(form.Get("alias"))
		err = h.cards.SetAlias(id, alias, form.Get("move-from"))
		var taken *store.AliasTakenError
		if errors.As(err, &taken) {
			extra = view{"MoveAlias": alias, "MoveFrom": taken.Card}
			err = userError(fmt.Sprintf("Another card, “%s”, uses that readable link.", taken.Card.Name))
		} else if errors.Is(err, store.ErrBadAlias) {
			err = badAlias
		}
	case "gate":
		var gate *store.Gate
		if gate, err = readGate(form); err == nil {
			done, err = "gate", h.cards.SetGate(id, gate)
		}
	case "on":
		done, err = "on", h.cards.SetEnabled(id, true)
	case "off":
		done, err = "off", h.cards.SetEnabled(id, false)
	default:
		err = userError("Nothing was changed. Go back and try again.")
	}
	h.changed(w, r, id, done, extra, err)
}

// changed shows the card again after a change, with the error if there was one.
func (h *Handler) changed(w http.ResponseWriter, r *http.Request, id, done string, extra view, err error) {
	var own userError
	if errors.As(err, &own) {
		card, getErr := h.cards.Get(id)
		if getErr != nil {
			h.failed(w, r, getErr)
			return
		}
		v := h.cardView(card).with("Error", own.Error())
		for name, value := range extra {
			v[name] = value
		}
		h.render(w, http.StatusUnprocessableEntity, "card", v)
		return
	}
	if err != nil {
		h.failed(w, r, err)
		return
	}
	h.done(w, r, "/cards/"+id+"?done="+done)
}

func (h *Handler) newLink(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	_, err := h.cards.NewLink(id, h.form(w, r).Get("drop-alias") == "yes")
	h.changed(w, r, id, "new-link", nil, err)
}

func (h *Handler) deleteCard(w http.ResponseWriter, r *http.Request) {
	if err := h.cards.Delete(r.PathValue("id")); err != nil {
		h.failed(w, r, err)
		return
	}
	h.done(w, r, "/?done=deleted")
}

// readGate reads the choice of who can open a card. It returns nil for anyone with the link.
func readGate(form formValues) (*store.Gate, error) {
	var prompt, answer string
	switch form.Get("who") {
	case "", "anyone":
		return nil, nil
	case "password":
		prompt, answer = store.PasswordPrompt, auth.CleanAnswer(form.Get("password"))
		if answer == "" {
			return nil, userError("Type the password that visitors need.")
		}
	case "question":
		prompt, answer = cleanText(form.Get("question"), 200), auth.CleanAnswer(form.Get("answer"))
		if prompt == "" || answer == "" {
			return nil, userError("Type both the question and its answer.")
		}
	default:
		return nil, userError("Choose who can open the card.")
	}
	if len([]rune(answer)) > 200 {
		return nil, userError("Use at most 200 characters for the password or answer.")
	}
	hash, err := auth.Hash(answer)
	return &store.Gate{Prompt: prompt, AnswerHash: hash}, err
}

const badAlias = userError("A readable link needs 3 to 40 letters (a to z), numbers or hyphens, and cannot start or end with a hyphen.")

func (h *Handler) aliasFree(alias string) error {
	if alias == "" {
		return nil
	}
	if !store.ValidAlias(alias) {
		return badAlias
	}
	card, err := h.cards.ByAlias(alias)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return userError(fmt.Sprintf("Another card, “%s”, uses that readable link. Choose another, or leave it empty and move it later from the card's page.", card.Name))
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
