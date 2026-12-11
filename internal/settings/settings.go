// Package settings stores hopper's own preferences (not ssh options) in
// $XDG_CONFIG_HOME/hopper/settings.json, by default ~/.config/hopper.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Settings are the user preferences that survive restarts.
type Settings struct {
	// SortAZ lists servers by name instead of config file order.
	SortAZ bool `json:"sort_az"`
	// HideDetails shows only the host names in the server list, without
	// user@hostname:port.
	HideDetails bool `json:"hide_details"`
}

// Path returns the settings file location.
func Path() (string, error) {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "hopper", "settings.json"), nil
}

// Load reads the settings; a missing file gives the defaults.
func Load(path string) (Settings, error) {
	var s Settings
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(b, &s)
	return s, err
}

// Save writes the settings, creating the directory if needed.
func Save(path string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
