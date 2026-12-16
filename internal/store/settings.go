package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
)

const settingsFile = "settings.json"

// Settings are what the owner chooses for the whole app. Both sides read them.
type Settings struct {
	ShareURL   string `json:"shareUrl"` // such as https://share.example.com; empty until the first visit
	TimeZone   string `json:"timeZone,omitempty"`
	PreviewKey []byte `json:"previewKey"` // signs preview addresses
}

// Share returns the share address, or nil when there is none yet.
func (s *Settings) Share() *url.URL {
	u, err := url.Parse(s.ShareURL)
	if err != nil || u.Host == "" {
		return nil
	}
	return u
}

// Settings reads the settings. Before the first visit they are empty.
func (r *Reader) Settings() (*Settings, error) {
	s := &Settings{}
	b, err := r.root.ReadFile(r.path(settingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	return s, json.Unmarshal(b, s)
}

// ChangeSettings edits the settings and saves them.
func (s *Store) ChangeSettings(edit func(*Settings)) (*Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.Settings()
	if err != nil {
		return nil, err
	}
	edit(c)
	if len(c.PreviewKey) < 32 {
		c.PreviewKey = randomBytes(32)
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, err
	}
	return c, s.writeFile(s.path(settingsFile), append(b, '\n'))
}
