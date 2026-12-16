package web

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestVisitorPageStyle checks that the browser will accept the page's stylesheet.
func TestVisitorPageStyle(t *testing.T) {
	w := httptest.NewRecorder()
	NewVisitorPage(`{{define "title"}}T{{end}}{{define "body"}}B{{end}}`).Write(w, 200, nil)
	_, rest, _ := strings.Cut(w.Body.String(), "<style>")
	style, _, found := strings.Cut(rest, "</style>")
	sum := sha256.Sum256([]byte(style))
	want := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	if policy := w.Header().Get("Content-Security-Policy"); !found || !strings.Contains(policy, want) {
		t.Errorf("the policy does not allow the page's style\npolicy: %s\nwant:   %s", policy, want)
	}
	if strings.Count(w.Body.String(), "<style>") != 1 || strings.Contains(w.Body.String(), "style=") {
		t.Error("the page has a style that the policy blocks")
	}
}
