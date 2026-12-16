package auth

import (
	"bytes"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestHash(t *testing.T) {
	h, err := Hash("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := Verify("correct horse", h); !ok || err != nil {
		t.Errorf("right secret: %v, %v", ok, err)
	}
	if ok, _ := Verify("wrong horse", h); ok {
		t.Error("a wrong secret was accepted")
	}
	for _, bad := range []string{"", "plain", hashPrefix, hashPrefix + "$", hashPrefix + "AAAA$AAAA"} {
		if ok, err := Verify("", bad); ok || err == nil {
			t.Errorf("stored %q: %v, %v", bad, ok, err)
		}
	}
}

func TestSign(t *testing.T) {
	key, other := bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32)
	now := time.Unix(1000, 0)
	v := Sign(key, "owner", now.Add(time.Minute))
	if !Signed(key, "owner", v, now) {
		t.Error("a good value was refused")
	}
	for name, ok := range map[string]bool{
		"other key":     Signed(other, "owner", v, now),
		"other purpose": Signed(key, "site", v, now),
		"expired":       Signed(key, "owner", v, now.Add(time.Minute)),
		"longer expiry": Signed(key, "owner", "9"+v, now),
		"empty":         Signed(key, "owner", "", now),
		"empty key":     Signed(nil, "owner", Sign(nil, "owner", now.Add(time.Minute)), now),
	} {
		if ok {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := NewLimiter(2, time.Minute)
	l.now = func() time.Time { return now }
	if !l.Take("a") || !l.Take("a") || l.Take("a") {
		t.Error("want two tries")
	}
	if !l.Take("b") {
		t.Error("another visitor was blocked")
	}
	l.GiveBack("a")
	if !l.Take("a") || l.Take("a") {
		t.Error("want one try back")
	}
	now = now.Add(2 * time.Minute)
	if !l.Take("a") {
		t.Error("still blocked after the period")
	}
	if len(l.tries) != 1 {
		t.Errorf("old keys were kept: %d", len(l.tries))
	}
}

func TestVisitor(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	tests := []struct{ name, remote, forwarded, want string }{
		{"direct", "198.51.100.7:1", "", "198.51.100.7"},
		{"direct with a made-up header", "198.51.100.7:1", "203.0.113.9", "198.51.100.7"},
		{"behind a proxy", "192.0.2.1:1", "203.0.113.9", "203.0.113.9"},
		{"behind two proxies", "192.0.2.1:1", "203.0.113.9, 192.0.2.2", "203.0.113.9"},
		{"made-up start", "192.0.2.1:1", "10.9.9.9, 203.0.113.9", "203.0.113.9"},
		{"broken header", "192.0.2.1:1", "nonsense", "192.0.2.1"},
		{"IPv6", "[2001:db8:1:2:3::4]:1", "", "2001:db8:1:2::/64"},
		{"IPv4 inside IPv6", "[::ffff:192.0.2.1]:1", "203.0.113.9", "203.0.113.9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tt.remote
			if tt.forwarded != "" {
				r.Header.Set("X-Forwarded-For", tt.forwarded)
			}
			if got := Visitor(r, proxies); got != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestNetwork(t *testing.T) {
	for visitor, want := range map[string]string{
		"192.0.2.7": "192.0.2.7", "unknown": "unknown", "2001:db8:1:2::/64": "2001:db8:1::/48", "2001:db8:1:ffff::/64": "2001:db8:1::/48",
	} {
		if got := Network(visitor); got != want {
			t.Errorf("Network(%q) = %q, want %q", visitor, got, want)
		}
	}
}
