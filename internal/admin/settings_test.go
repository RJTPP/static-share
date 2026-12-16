package admin

import (
	"strings"
	"testing"
)

func (b *browser) shareAddress() string {
	b.t.Helper()
	var s struct{ ShareURL string }
	b.answer(b.get("/api/state"), &s)
	return s.ShareURL
}

func TestShareAddress(t *testing.T) {
	b := loggedIn(t)
	id := b.site("One").ID
	// The first value comes from an older installation. After that the owner decides.
	if got := b.shareAddress(); got != "https://share.example.com" {
		t.Fatalf("address = %q", got)
	}
	b.says(b.ask("PUT", "settings", `{"shareUrl":" Sites.Example.com/ "}`), 200)
	b.restart()
	if got := b.shareAddress(); got != "https://sites.example.com" {
		t.Errorf("address = %q after a restart", got)
	}
	b.says(b.get("/api/state"), 200, `"link":"https://sites.example.com/s/`+b.stored(id).Token+`/"`)
	if policy := b.get("/").Header().Get("Content-Security-Policy"); !strings.Contains(policy, "frame-src 'self' https://sites.example.com;") {
		t.Errorf("policy = %q", policy)
	}

	for value, want := range map[string]string{
		"":                                    "Type an address",
		"sites":                               "Type an address",
		"ftp://sites.example.com":             "Type an address",
		"https://a:b@example.com":             "Type an address",
		"https://example.com/sites":           "after the domain",
		"https://example.com?x":               "after the domain",
		"share-admin.example.com":             "log in address",
		"http://SHARE-ADMIN.example.com:8443": "log in address",
	} {
		b.says(b.ask("PUT", "settings", `{"shareUrl":"`+value+`"}`), 422, want)
	}
	for _, value := range []string{"http://localhost:8080", "http://192.0.2.7:8080", "http://[2001:db8::1]:8080"} {
		b.says(b.ask("PUT", "settings", `{"shareUrl":"`+value+`"}`), 200, value)
	}
}

func TestNoShareAddressYet(t *testing.T) {
	b := newBrowser(t)
	for _, value := range []string{"", "not an address", address} { // a bad one must not stop the app
		b.dir = t.TempDir()
		b.restartWith(value)
		b.cookie = nil
		b.says(b.ask("POST", "setup", `{"password":"`+password+`"}`), 200)
		if got := b.shareAddress(); got != "" {
			t.Errorf("%q: address = %q", value, got)
		}
		site := b.site("One")
		if site.Link != "" {
			t.Errorf("link = %q", site.Link)
		}
		b.says(b.ask("GET", "sites/"+site.ID+"/qr", ""), 404)
	}
}

func TestTimeZone(t *testing.T) {
	b := loggedIn(t)
	b.says(b.ask("PUT", "settings", `{"timeZone":"Asia/Tokyo"}`), 200, "Asia/Tokyo", "https://share.example.com")
	for _, zone := range []string{"Local", "Nowhere", "../../etc/passwd"} {
		b.says(b.ask("PUT", "settings", `{"timeZone":"`+zone+`"}`), 422)
	}
}

// TestPreviewKeyStays checks that a restart does not end the previews that are open.
func TestPreviewKeyStays(t *testing.T) {
	b := loggedIn(t)
	before, _ := b.h.sites.Settings()
	b.restart()
	after, err := b.h.sites.Settings()
	if err != nil || len(after.PreviewKey) < 32 || string(before.PreviewKey) != string(after.PreviewKey) {
		t.Errorf("the key changed: %v", err)
	}
	if strings.Contains(b.get("/api/state").Body.String(), "reviewKey") {
		t.Error("the key is sent to the browser")
	}
}
