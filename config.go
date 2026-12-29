package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// FactoryConfig represents an optional apps-factory.json multi-app manifest.
// Keeps clean boundaries between ios, tvos, and macos targets.
type FactoryConfig struct {
	Apps map[string]AppConfig `json:"apps"`
}

// AppConfig defines per-app defaults inside apps-factory.json.
type AppConfig struct {
	Dir           string `json:"dir"`
	Platform      string `json:"platform"` // "ios", "tvos", or "macos"
	Scheme        string `json:"scheme,omitempty"`
	BundleID      string `json:"bundle_id,omitempty"`
	TeamID        string `json:"team_id,omitempty"`
	PrivacyURL    string `json:"privacy_url,omitempty"`
	Metadata      string `json:"metadata_file,omitempty"`
	ExportOptions string `json:"export_options,omitempty"`
}

// LoadFactoryConfig loads apps-factory.json from dir if present.
func LoadFactoryConfig(dir string) (*FactoryConfig, error) {
	path := filepath.Join(dir, "apps-factory.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var cfg FactoryConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ResolveAppPath resolves a path from apps-factory.json relative to the manifest directory.
func ResolveAppPath(manifestDir, p string) string {
	if p == "" {
		return manifestDir
	}
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(manifestDir, p)
}

// SortedAppNames returns app keys in deterministic sorted order.
func (c *FactoryConfig) SortedAppNames() []string {
	if c == nil {
		return nil
	}
	names := make([]string, 0, len(c.Apps))
	for k := range c.Apps {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// InitFactoryFiles creates a starter apps-factory.json (and metadata.example.json) in dir.
func InitFactoryFiles(dir string, force bool) (string, error) {
	return initialize(dir, force, nil)
}
func initialize(dir string, force bool, discovered *FactoryConfig) (string, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return "", err
	}
	cfgPath := filepath.Join(absDir, "apps-factory.json")
	if !force {
		if _, statErr := os.Stat(cfgPath); statErr == nil {
			return "", fmt.Errorf("apps-factory.json already exists in %s (use --force to overwrite)", absDir)
		}
	}

	sample := FactoryConfig{
		Apps: map[string]AppConfig{
			"ios-app": {
				Dir:      ".",
				Platform: "ios",
			},
			"tv-app": {
				Dir:      ".",
				Platform: "tvos",
			},
		},
	}
	if discovered != nil {
		sample = *discovered
	}
	b, err := json.MarshalIndent(sample, "", "  ")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(cfgPath, append(b, '\n'), 0o644); err != nil {
		return "", err
	}

	metaExamplePath := filepath.Join(absDir, "metadata.example.json")
	if force || fileNotExists(metaExamplePath) {
		metaExample := `{
  "title": "MyApp",
  "subtitle": "Fast, focused utility",
  "keywords": "productivity,utility,appletv,ios",
  "promotional_text": "Now available on iPhone, iPad, and Apple TV.",
  "description": "Replace with your App Store description (max 4000 characters).",
  "release_notes": "Initial v1.0.0 release.",
  "privacy_url": "https://example.com/privacy"
}
`
		if err := os.WriteFile(metaExamplePath, []byte(metaExample), 0o644); err != nil {
			return "", err
		}
	}
	return cfgPath, nil
}

func fileNotExists(p string) bool {
	_, err := os.Stat(p)
	return os.IsNotExist(err)
}
