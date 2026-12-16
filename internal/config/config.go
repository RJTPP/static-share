// Package config reads the app's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds the settings for both the client and the admin.
type Config struct {
	ShareURL  *url.URL // public address of the client
	AdminURL  *url.URL // address of the admin; nil in the client
	DataDir   string
	Listen    string
	Proxies   []netip.Prefix // proxies allowed to state the visitor's address
	MaxUpload int64          // bytes
}

// Client reads the settings the client needs.
func Client() (*Config, error) { return load(os.Getenv, false) }

// Admin reads the settings the admin needs.
func Admin() (*Config, error) { return load(os.Getenv, true) }

func load(env func(string) string, admin bool) (*Config, error) {
	or := func(name, fallback string) string {
		if v := strings.TrimSpace(env(name)); v != "" {
			return v
		}
		return fallback
	}
	c := &Config{DataDir: or("DATA_DIR", "/data"), Listen: or("LISTEN", ":8080")}

	var err error
	if c.ShareURL, err = origin("SHARE_URL", or("SHARE_URL", "")); err != nil {
		return nil, err
	}
	for _, s := range strings.FieldsFunc(or("TRUST_PROXY", ""), func(r rune) bool { return r == ',' || r == ' ' }) {
		p, err := prefix(s)
		if err != nil {
			return nil, fmt.Errorf("TRUST_PROXY: %q is not an IP address or range", s)
		}
		c.Proxies = append(c.Proxies, p)
	}
	if !admin {
		return c, nil
	}

	if c.AdminURL, err = origin("ADMIN_URL", or("ADMIN_URL", "")); err != nil {
		return nil, err
	}
	// Ports do not count: browsers share cookies between ports of one hostname.
	if strings.EqualFold(c.AdminURL.Hostname(), c.ShareURL.Hostname()) {
		return nil, errors.New("ADMIN_URL and SHARE_URL must use different hostnames, so that a site cannot reach the admin")
	}
	mb, err := strconv.ParseInt(or("MAX_UPLOAD_MB", "95"), 10, 32)
	if err != nil || mb < 1 {
		return nil, errors.New("MAX_UPLOAD_MB must be a whole number above 0")
	}
	c.MaxUpload = mb << 20
	return c, nil
}

// SharesDir is the part of the data folder that the client reads.
func (c *Config) SharesDir() string { return filepath.Join(c.DataDir, "shares") }

func origin(name, value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
		strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, fmt.Errorf("%s must be an address such as https://share.example.com, without a path", name)
	}
	return &url.URL{Scheme: u.Scheme, Host: strings.ToLower(u.Host)}, nil
}

func prefix(s string) (netip.Prefix, error) {
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		return p.Masked(), err
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Prefix{}, err
	}
	return a.Prefix(a.BitLen())
}
