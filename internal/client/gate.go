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
{{define "body"}}{{scene "gate"}}
<form class="panel grid w-full gap-4 p-6" method="post" action="/unlock/{{.Token}}">
<h1><label for="answer">{{.Prompt}}</label></h1>
<input id="answer" class="input text-center{{if .Error}} border-bad{{end}}" name="answer" type="{{if .Password}}password{{else}}text{{end}}"{{if .Error}} aria-describedby="problem"{{end}} autocomplete="off" autocapitalize="none" spellcheck="false" maxlength="1000" required autofocus>
{{with .Error}}<p id="problem" class="font-semibold text-bad" role="alert">{{.}}</p>{{end}}
<button class="btn">Open</button>
</form>{{end}}`)

// gate asks the visitor for the answer.
func (h *Handler) gate(w http.ResponseWriter, site *store.Site, status int, problem string) {
	gatePage.Write(w, status, map[string]any{
		"Token": site.Token, "Prompt": site.Gate.Prompt, "Error": problem,
		"Password": site.Gate.Prompt == store.PasswordPrompt,
	})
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
		h.gate(w, site, http.StatusTooManyRequests, "There were a lot of tries. Wait an hour, then try again.")
		return
	}
	if !h.perVisitor.Take(visitor) {
		h.perSite.GiveBack(all)
		h.gate(w, site, http.StatusTooManyRequests, "That was a lot of tries. Wait 15 minutes, then try again.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAnswer)
	right := false
	if err := r.ParseForm(); err == nil {
		right, err = auth.Verify(auth.CleanAnswer(r.PostForm.Get("answer")), site.Gate.AnswerHash)
		if err != nil {
			slog.Error("could not check an answer", "site", site.ID, "error", err)
			http.Error(w, "Something went wrong. Try again later.", http.StatusInternalServerError)
			return
		}
	} else if tooBig := (*http.MaxBytesError)(nil); !errors.As(err, &tooBig) {
		slog.Warn("could not read an answer", "site", site.ID)
	}
	if !right {
		h.gate(w, site, http.StatusForbidden, "That’s not it. Try again.")
		return
	}
	h.perVisitor.GiveBack(visitor)
	h.perSite.GiveBack(all)
	http.SetCookie(w, &http.Cookie{
		Name: unlockCookie, Value: auth.Sign(site.UnlockKey, "site "+site.ID, time.Now().Add(unlockLife)),
		Path: "/s/" + site.Token + "/", MaxAge: int(unlockLife.Seconds()),
		HttpOnly: true, Secure: h.cfg.ShareURL.Scheme == "https", SameSite: http.SameSiteLaxMode,
	})
	h.toSite(w, site)
}

func (h *Handler) toSite(w http.ResponseWriter, site *store.Site) {
	web.PrivateHeaders(w.Header())
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", "/s/"+site.Token+"/")
	w.WriteHeader(http.StatusSeeOther)
}
