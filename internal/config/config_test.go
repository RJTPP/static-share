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
		{"several addresses", "ADMIN_URL", "https://share-admin.example.com, http://192.0.2.10:8081", false},
		{"one of several is wrong", "ADMIN_URL", "https://share-admin.example.com,192.0.2.10", true},
		{"http and https of one host", "ADMIN_URL", "https://share-admin.example.com,http://Share-Admin.example.com:8081", true},
		{"only a comma", "ADMIN_URL", ",", true},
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

func TestSeveralAdminAddresses(t *testing.T) {
	all, err := origins("https://Share-Admin.example.com:443/,http://192.0.2.10:8081 https://share-admin.example.com")
	if err != nil || len(all) != 2 || all[0].String() != "https://share-admin.example.com" || all[1].String() != "http://192.0.2.10:8081" {
		t.Errorf("%v, %v", all, err)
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

func TestGateTries(t *testing.T) {
	for value, want := range map[string]int{"": 10, "3": 3, "0": 0, "-1": 0, "many": 0, "10001": 0} {
		c, err := load(func(k string) string {
			if k == "GATE_TRIES" {
				return value
			}
			return ""
		}, false)
		if want == 0 && err == nil || want > 0 && (err != nil || c.GateTries != want || c.SiteTries != 100) {
			t.Errorf("%q: %+v, %v", value, c, err)
		}
	}
}
