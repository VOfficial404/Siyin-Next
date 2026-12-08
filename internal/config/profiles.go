package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ClientProfile stores a saved server connection for the CLI and MyGo client app.
type ClientProfile struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	Token   string `json:"token"`
	Voice   string `json:"voice,omitempty"`
	IsLocal bool   `json:"is_local,omitempty"`
}

// ClientStore persists saved connection profiles and active selection.
type ClientStore struct {
	Active   string          `json:"active"`
	Profiles []ClientProfile `json:"profiles"`
}

// DefaultClientStore returns a store pre-populated with the local loopback profile.
func DefaultClientStore(localToken string) *ClientStore {
	return &ClientStore{
		Active: "local",
		Profiles: []ClientProfile{
			{
				Name:    "local",
				BaseURL: "http://127.0.0.1:9881",
				Token:   localToken,
				Voice:   "si",
				IsLocal: true,
			},
		},
	}
}

// DefaultClientStorePath returns a user-scoped cross-platform config path.
func DefaultClientStorePath() string {
	if env := os.Getenv("SIYIN_CLIENT_CONFIG"); env != "" {
		return env
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return filepath.Join(".", "siyin-profiles.json")
	}
	return filepath.Join(dir, "Siyin-Next", "profiles.json")
}

// LoadClientStore loads saved client profiles or creates a default store.
func LoadClientStore(path, fallbackLocalToken string) (*ClientStore, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultClientStore(fallbackLocalToken), nil
		}
		return nil, err
	}
	var st ClientStore
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	if len(st.Profiles) == 0 {
		return DefaultClientStore(fallbackLocalToken), nil
	}
	if st.Active == "" {
		st.Active = st.Profiles[0].Name
	}
	return &st, nil
}

// SaveClientStore writes client profiles atomically.
func SaveClientStore(path string, st *ClientStore) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Current returns the active profile (or the first available profile).
func (s *ClientStore) Current() ClientProfile {
	for _, p := range s.Profiles {
		if p.Name == s.Active {
			return p
		}
	}
	if len(s.Profiles) > 0 {
		return s.Profiles[0]
	}
	return ClientProfile{Name: "local", BaseURL: "http://127.0.0.1:9881", Voice: "si", IsLocal: true}
}

// Upsert inserts or replaces a profile by name.
func (s *ClientStore) Upsert(p ClientProfile) {
	for i := range s.Profiles {
		if s.Profiles[i].Name == p.Name {
			s.Profiles[i] = p
			return
		}
	}
	s.Profiles = append(s.Profiles, p)
}

// Remove deletes a profile by name.
func (s *ClientStore) Remove(name string) bool {
	for i := range s.Profiles {
		if s.Profiles[i].Name == name {
			s.Profiles = append(s.Profiles[:i], s.Profiles[i+1:]...)
			if s.Active == name && len(s.Profiles) > 0 {
				s.Active = s.Profiles[0].Name
			}
			return true
		}
	}
	return false
}

// EnsureLocalToken synchronizes the 'local' profile with the active local
// gateway URL and admin token so desktop startup never hits stale 401 errors.
// It returns true if the store was modified.
func (s *ClientStore) EnsureLocalToken(baseURL, token string) bool {
	if s == nil {
		return false
	}
	baseURL = strings.TrimSpace(baseURL)
	token = strings.TrimSpace(token)
	if baseURL == "" && token == "" {
		return false
	}
	idx := -1
	for i := range s.Profiles {
		if s.Profiles[i].Name == "local" {
			idx = i
			break
		}
		if idx < 0 && s.Profiles[i].IsLocal {
			idx = i
		}
	}
	if idx >= 0 {
		changed := false
		if baseURL != "" && s.Profiles[idx].BaseURL != baseURL {
			s.Profiles[idx].BaseURL = baseURL
			changed = true
		}
		if token != "" && s.Profiles[idx].Token != token {
			s.Profiles[idx].Token = token
			changed = true
		}
		if !s.Profiles[idx].IsLocal {
			s.Profiles[idx].IsLocal = true
			changed = true
		}
		return changed
	}
	if baseURL == "" {
		baseURL = "http://127.0.0.1:9881"
	}
	s.Profiles = append([]ClientProfile{{
		Name:    "local",
		BaseURL: baseURL,
		Token:   token,
		Voice:   "si",
		IsLocal: true,
	}}, s.Profiles...)
	if s.Active == "" {
		s.Active = "local"
	}
	return true
}
