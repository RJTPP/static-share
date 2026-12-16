package config

import "testing"

func TestLoad(t *testing.T) {
	ok := map[string]string{"SHARE_URL": "https://share.example.com/", "ADMIN_URL": "https://share-admin.example.com"}
	tests := []struct {
		name, key, value string
		wantErr          bool
	}{
		{"defaults", "", "", false},
		{"no share address", "SHARE_URL", "", false}, // the owner sets it in the app
		{"missing address", "ADMIN_URL", "", true},
		{"address with a path", "ADMIN_URL", "https://example.com/admin", true},
		{"not a web address", "ADMIN_URL", "ftp://example.com", true},
		{"proxy list", "TRUST_PROXY", "172.16.0.0/12, 192.0.2.1", false},
		{"bad proxy", "TRUST_PROXY", "proxy", true},
		{"bad upload size", "MAX_UPLOAD_MB", "lots", true},
		{"zero upload size", "MAX_UPLOAD_MB", "0", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := load(func(k string) string {
				if k == tt.key {
					return tt.value
				}
				return ok[k]
			}, true)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error: %v", err, tt.wantErr)
			}
		})
	}
}

func TestOriginAsBrowsersWriteIt(t *testing.T) {
	for value, want := range map[string]string{
		"https://Share.Example.com:443/": "https://share.example.com", "http://share.example.com:80": "http://share.example.com",
		"https://share.example.com:80": "https://share.example.com:80", "http://[2001:db8::1]:80": "http://[2001:db8::1]",
		"https://share.example.com:8443": "https://share.example.com:8443", "https://share.example.com:": "https://share.example.com",
	} {
		if u, err := Origin(value); err != nil || u.String() != want {
			t.Errorf("%s: %v, %v", value, u, err)
		}
	}
}
