package store

import (
	"strings"
	"time"

	"static-share/internal/auth"
)

// A preview address shows the owner a site, or a draft of one, as a visitor would see it. It works
// without the gate, so it is signed and ends after at most two days:
//
//	/p/site-<id>.<until>.<signature>/
//	/p/draft-<id>.<until>.<signature>/
const (
	previewSite  = "site-"
	previewDraft = "draft-"
)

// PreviewPath returns the path of a site's preview. It stays the same during a day, so the browser
// can keep what it has loaded.
func (s *Settings) PreviewPath(id string, now time.Time) string {
	return s.preview(previewSite+id, now)
}

// DraftPath returns the path of a draft's preview.
func (s *Settings) DraftPath(id string, now time.Time) string { return s.preview(previewDraft+id, now) }

func (s *Settings) preview(what string, now time.Time) string {
	until := now.UTC().Truncate(24 * time.Hour).Add(48 * time.Hour)
	return "/p/" + what + "." + auth.Sign(s.PreviewKey, "preview "+what, until) + "/"
}

// Preview reads the part of a preview path after /p/. It returns the id of a site or a draft, or
// ErrNotFound when the address is not valid any more.
func (s *Settings) Preview(name string, now time.Time) (id string, draft bool, err error) {
	what, signature, _ := strings.Cut(name, ".")
	if !auth.Signed(s.PreviewKey, "preview "+what, signature, now) {
		return "", false, ErrNotFound
	}
	if id, ok := strings.CutPrefix(what, previewSite); ok && idPattern.MatchString(id) {
		return id, false, nil
	}
	if id, ok := strings.CutPrefix(what, previewDraft); ok && idPattern.MatchString(id) {
		return id, true, nil
	}
	return "", false, ErrNotFound
}
