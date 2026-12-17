// Package config reads the app's settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Config holds the settings for both the client and the admin.
type Config struct {
	ShareURL  string     // the first value of the share address, from an older installation
	AdminURLs []*url.URL // where the owner logs in, one or more; none in the client
	DataDir   string
	Listen    string
	Proxies   []netip.Prefix // proxies allowed to state the visitor's address
	MaxUpload int64          // bytes
	GateTries int            // wrong answers from one address before it has to wait
	SiteTries int            // wrong answers on one site before each address gets only one
	Version   string         // of the program, as the owner sees it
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

	for _, s := range list(or("TRUST_PROXY", "")) {
		p, err := prefix(s)
		if err != nil {
			return nil, fmt.Errorf("TRUST_PROXY: %q is not an IP address or range", s)
		}
		c.Proxies = append(c.Proxies, p)
	}
	if !admin {
		for _, s := range []struct {
			name, fallback string
			to             *int
		}{{"GATE_TRIES", "10", &c.GateTries}, {"GATE_SITE_TRIES", "100", &c.SiteTries}} {
			n, err := strconv.Atoi(or(s.name, s.fallback))
			if err != nil || n < 1 || n > 10000 {
				return nil, fmt.Errorf("%s must be a whole number from 1 to 10000", s.name)
			}
			*s.to = n
		}
		return c, nil
	}

	var err error
	if c.AdminURLs, err = origins(or("ADMIN_URL", "")); err != nil {
		return nil, err
	}
	c.ShareURL = or("SHARE_URL", "")
	mb, err := strconv.ParseInt(or("MAX_UPLOAD_MB", "95"), 10, 32)
	if err != nil || mb < 1 {
		return nil, errors.New("MAX_UPLOAD_MB must be a whole number above 0")
	}
	c.MaxUpload = mb << 20
	return c, nil
}

// list splits "a, b". Commas and spaces both work.
func list(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
}

// origins reads the owner's addresses.
func origins(value string) ([]*url.URL, error) {
	var all []*url.URL
	for _, s := range list(value) {
		u, err := Origin(s)
		if err != nil {
			return nil, fmt.Errorf("ADMIN_URL: %q is not an address such as https://share-admin.example.com, without a path", s)
		}
		// Browsers send the cookie of an http address to the https one too, when the hostname is the same.
		if slices.ContainsFunc(all, func(o *url.URL) bool { return o.Hostname() == u.Hostname() && o.Scheme != u.Scheme }) {
			return nil, fmt.Errorf("ADMIN_URL: %s is listed with both http and https; keep only the https one", u.Hostname())
		}
		if !slices.ContainsFunc(all, func(o *url.URL) bool { return o.String() == u.String() }) {
			all = append(all, u)
		}
	}
	if len(all) == 0 {
		return nil, errors.New("ADMIN_URL must be an address such as https://share-admin.example.com")
	}
	return all, nil
}

// SharesDir is the part of the data folder that the client reads.
func (c *Config) SharesDir() string { return filepath.Join(c.DataDir, "shares") }

// OpensDir is the part that the client writes.
func (c *Config) OpensDir() string { return filepath.Join(c.DataDir, "opens") }

// Errors from Origin.
var (
	ErrNotAddress = errors.New("config: not a web address")
	ErrHasPath    = errors.New("config: the address has more than a hostname")
)

// Origin reads a web address that has only a scheme, a hostname and perhaps a port. It leaves out the
// usual port, as browsers do.
func Origin(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return nil, ErrNotAddress
	}
	if strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, ErrHasPath
	}
	host := strings.ToLower(u.Host)
	if u.Scheme == "https" {
		host = strings.TrimSuffix(host, ":443")
	} else {
		host = strings.TrimSuffix(host, ":80")
	}
	return &url.URL{Scheme: u.Scheme, Host: strings.TrimSuffix(host, ":")}, nil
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
