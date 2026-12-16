package config

import "testing"

func TestLoad(t *testing.T) {
	ok := map[string]string{"SHARE_URL": "https://share.example.com/", "ADMIN_URL": "https://share-admin.example.com"}
	tests := []struct {
		name, key, value string
		wantErr          bool
	}{
		{"defaults", "", "", false},
		{"same hostname", "ADMIN_URL", "https://share.example.com", true},
		{"same hostname on another port", "ADMIN_URL", "https://Share.example.com:8443", true},
		{"missing share address", "SHARE_URL", "", true},
		{"address with a path", "SHARE_URL", "https://example.com/sites", true},
		{"not a web address", "SHARE_URL", "ftp://example.com", true},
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
