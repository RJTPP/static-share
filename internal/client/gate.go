package client

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"static-share/internal/auth"
	"static-share/internal/store"
	"static-share/internal/web"
)

const (
	unlockLife   = 30 * 24 * time.Hour
	unlockCookie = "unlock"
	maxAnswer    = 16 << 10
)

var gatePage = web.NewVisitorPage(`
{{define "title"}}This page is private{{end}}
{{define "body"}}<form method="post" action="/unlock/{{.Token}}">
<h1><label for="answer">{{.Prompt}}</label></h1>
{{with .Error}}<p role="alert">{{.}}</p>{{end}}
<p><input id="answer" name="answer" type="{{if .Password}}password{{else}}text{{end}}" autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="1000" required autofocus></p>
<button>Open</button>
</form>{{end}}`)

// gate asks the visitor for the answer.
func (h *Handler) gate(w http.ResponseWriter, card *store.Card, status int, problem string) {
	gatePage.Write(w, status, map[string]any{
		"Token": card.Token, "Prompt": card.Gate.Prompt, "Error": problem,
		"Password": card.Gate.Prompt == store.PasswordPrompt,
	})
}

func (h *Handler) unlocked(r *http.Request, card *store.Card) bool {
	if card.Gate == nil {
		return true
	}
	c, err := r.Cookie(unlockCookie)
	return err == nil && auth.Signed(card.UnlockKey, "card "+card.ID, c.Value, time.Now())
}

// unlock checks an answer sent from the gate page.
func (h *Handler) unlock(w http.ResponseWriter, r *http.Request) {
	card, err := h.cards.ByToken(strings.TrimPrefix(r.URL.Path, "/unlock/"))
	if err != nil || !card.Enabled {
		h.unavailable(w, err)
		return
	}
	// Going back to this address, or a gate that was just removed, leads to the card.
	if r.Method != http.MethodPost || card.Gate == nil {
		h.toCard(w, card)
		return
	}
	visitor, all := card.ID+" "+auth.Visitor(r, h.cfg.Proxies), card.ID
	if !h.perVisitor.Take(visitor) {
		h.gate(w, card, http.StatusTooManyRequests, "That was a lot of tries. Wait 15 minutes, then try again.")
		return
	}
	if !h.perCard.Take(all) {
		h.gate(w, card, http.StatusTooManyRequests, "There were a lot of tries. Wait an hour, then try again.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAnswer)
	right := false
	if err := r.ParseForm(); err == nil {
		right, err = auth.Verify(auth.CleanAnswer(r.PostForm.Get("answer")), card.Gate.AnswerHash)
		if err != nil {
			slog.Error("could not check an answer", "card", card.ID, "error", err)
			http.Error(w, "Something went wrong. Try again later.", http.StatusInternalServerError)
			return
		}
	} else if tooBig := (*http.MaxBytesError)(nil); !errors.As(err, &tooBig) {
		slog.Warn("could not read an answer", "card", card.ID)
	}
	if !right {
		h.gate(w, card, http.StatusForbidden, "That’s not it. Try again.")
		return
	}
	h.perVisitor.GiveBack(visitor)
	h.perCard.GiveBack(all)
	http.SetCookie(w, &http.Cookie{
		Name: unlockCookie, Value: auth.Sign(card.UnlockKey, "card "+card.ID, time.Now().Add(unlockLife)),
		Path: "/s/" + card.Token + "/", MaxAge: int(unlockLife.Seconds()),
		HttpOnly: true, Secure: h.cfg.ShareURL.Scheme == "https", SameSite: http.SameSiteLaxMode,
	})
	h.toCard(w, card)
}

func (h *Handler) toCard(w http.ResponseWriter, card *store.Card) {
	web.PrivateHeaders(w.Header())
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", "/s/"+card.Token+"/")
	w.WriteHeader(http.StatusSeeOther)
}
