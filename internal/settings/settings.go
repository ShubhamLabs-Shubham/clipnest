package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Config represents all user preferences and system settings for ClipNest.
type Config struct {
	StartOnLogin       bool   `json:"start_on_login"`
	HistoryEnabled     bool   `json:"history_enabled"`
	HistoryLimit       int    `json:"history_limit"`       // Max items count (e.g. 100). 0 means Unlimited.
	RetentionDays      int    `json:"retention_days"`      // Days to keep history (e.g. 30). 0 means Forever.
	Shortcut           string `json:"shortcut"`            // Activation shortcut (e.g. "Super+V").
	MaxImageSizeMB     int    `json:"max_image_size_mb"`   // Max size of stored images (e.g. 25).
	ClearHistoryOnExit bool   `json:"clear_history_on_exit"`
	Theme              string `json:"theme"`               // "system", "light", "dark".
	DatabasePath       string `json:"database_path"`
	LogLevel           string `json:"log_level"`           // "DEBUG", "INFO", "WARN", "ERROR".
}

// GetDefaultConfig returns standard configuration settings.
func GetDefaultConfig() *Config {
	homeDir, _ := os.UserHomeDir()
	dbDir := filepath.Join(homeDir, ".local", "share", "clipnest")
	return &Config{
		StartOnLogin:       true,
		HistoryEnabled:     true,
		HistoryLimit:       100,
		RetentionDays:      30,
		Shortcut:           "Super+V",
		MaxImageSizeMB:     25,
		ClearHistoryOnExit: false,
		Theme:              "system",
		DatabasePath:       filepath.Join(dbDir, "clipnest.db"),
		LogLevel:           "INFO",
	}
}

// GetConfigFilePath returns the resolved platform-specific settings file path (~/.config/clipnest/config.json).
func GetConfigFilePath() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, ".config", "clipnest", "config.json"), nil
}

// LoadConfig retrieves the config.json. If it does not exist, it saves defaults.
func LoadConfig() (*Config, error) {
	path, err := GetConfigFilePath()
	if err != nil {
		return nil, err
	}

	// Create directories if missing
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}

	// If file doesn't exist, create it with defaults
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		cfg := GetDefaultConfig()
		if err := SaveConfig(cfg); err != nil {
			return nil, err
		}
		return cfg, nil
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	cfg := &Config{}
	if err := json.NewDecoder(file).Decode(cfg); err != nil {
		// fallback on corruption
		return GetDefaultConfig(), nil
	}

	return cfg, nil
}

// SaveConfig commits the configuration parameters to ~/.config/clipnest/config.json.
func SaveConfig(cfg *Config) error {
	path, err := GetConfigFilePath()
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer file.Close()

	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(cfg)
}
