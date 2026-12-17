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
	"static-share/internal/words"
)

const (
	unlockLife   = 30 * 24 * time.Hour
	unlockCookie = "unlock"
	maxAnswer    = 16 << 10
)

var gatePage = web.NewVisitorPage(`
{{define "title"}}{{t "visit.private"}}{{end}}
{{define "body"}}{{closed}}
<form method="post" action="/unlock/{{.Token}}">
{{if .Locked}}<div class="words"><h1>{{t "visit.lockedTitle"}}</h1><p class="dim" role="alert">{{.Locked}}</p></div>
{{else}}<div class="words">{{with .From}}<p class="dim">{{t "visit.from" "name" .}}</p>{{end}}<h1>{{or .Question (t "visit.private")}}</h1></div>
<div><label for="answer">{{if .Question}}{{t "visit.answer"}}{{else}}{{t "visit.password"}}{{end}}</label>
<input id="answer" name="answer" type="{{if .Question}}text{{else}}password{{end}}"{{if .Error}} aria-invalid="true" aria-describedby="problem"{{end}} autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="1000" required autofocus>
{{with .Error}}<p id="problem" class="problem" role="alert">{{.}}</p>{{end}}</div>
<button>{{t "visit.open"}}</button>{{end}}
</form>
{{if not .Locked}}<p class="dim">{{t "visit.ask"}}</p>{{end}}{{end}}`)

// gate asks the visitor for the answer. After too many tries it says so instead.
func (h *Handler) gate(w http.ResponseWriter, site *store.Site, status int, problem string) {
	v := map[string]any{"Token": site.Token, "From": site.Gate.From, "Question": "", "Error": problem, "Locked": ""}
	if site.Gate.Prompt != store.PasswordPrompt {
		v["Question"] = site.Gate.Prompt
	}
	if status == http.StatusTooManyRequests {
		v["Locked"] = problem
	}
	gatePage.Write(w, status, v)
}

func (h *Handler) unlocked(r *http.Request, site *store.Site) bool {
	if site.Gate == nil {
		return true
	}
	c, err := r.Cookie(unlockCookie)
	return err == nil && auth.Signed(site.UnlockKey, "site "+site.ID, c.Value, time.Now())
}

// unlock checks an answer sent from the gate page.
func (h *Handler) unlock(w http.ResponseWriter, r *http.Request) {
	site, err := h.sites.ByToken(strings.TrimPrefix(r.URL.Path, "/unlock/"))
	if err != nil || !site.Enabled {
		h.unavailable(w, err)
		return
	}
	// Going back to this address, or a gate that was just removed, leads to the site.
	if r.Method != http.MethodPost || site.Gate == nil {
		h.toSite(w, site)
		return
	}
	visitor, all := site.ID+" "+auth.Visitor(r, h.cfg.Proxies), site.ID
	// The site's limit comes first, so a site that is locked stops recording visitors.
	if !h.perSite.Take(all) {
		h.gate(w, site, http.StatusTooManyRequests, words.T("visit.lockedAll"))
		return
	}
	if !h.perVisitor.Take(visitor) {
		h.perSite.GiveBack(all)
		h.gate(w, site, http.StatusTooManyRequests, words.T("visit.locked"))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAnswer)
	right := false
	if err := r.ParseForm(); err == nil {
		right, err = auth.Verify(auth.CleanAnswer(r.PostForm.Get("answer"), site.Gate.Exact), site.Gate.AnswerHash)
		if err != nil {
			slog.Error("could not check an answer", "site", site.ID, "error", err)
			http.Error(w, words.T("visit.failed"), http.StatusInternalServerError)
			return
		}
	} else if tooBig := (*http.MaxBytesError)(nil); !errors.As(err, &tooBig) {
		slog.Warn("could not read an answer", "site", site.ID)
	}
	if !right {
		h.gate(w, site, http.StatusForbidden, words.T("visit.wrong"))
		return
	}
	h.perVisitor.GiveBack(visitor)
	h.perSite.GiveBack(all)
	h.countOpen(r, site.ID)
	http.SetCookie(w, &http.Cookie{
		Name: unlockCookie, Value: auth.Sign(site.UnlockKey, "site "+site.ID, time.Now().Add(unlockLife)),
		Path: "/s/" + site.Token + "/", MaxAge: int(unlockLife.Seconds()),
		HttpOnly: true, Secure: h.secure(), SameSite: http.SameSiteLaxMode,
	})
	h.toSite(w, site)
}

// secure is false only for a share address that is known not to use https.
func (h *Handler) secure() bool {
	u := h.share()
	return u == nil || u.Scheme == "https"
}

func (h *Handler) toSite(w http.ResponseWriter, site *store.Site) {
	web.PrivateHeaders(w.Header())
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", "/s/"+site.Token+"/")
	w.WriteHeader(http.StatusSeeOther)
}
