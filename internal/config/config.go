// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

// Package config reads and writes the sayflow configuration file.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// VoiceConfig describes the Piper model associated with one language.
type VoiceConfig struct {
	ModelPath  string `json:"model_path"`
	SampleRate int    `json:"sample_rate"`
}

// Config holds all user configurable settings.
type Config struct {
	Speed       float64                `json:"speed"`
	BufferUS    int                    `json:"buffer_us"`
	PiperBin    string                 `json:"piper_bin"`
	AplayBin    string                 `json:"aplay_bin"`
	VoicesDir   string                 `json:"voices_dir"`
	DefaultLang string                 `json:"default_lang"`
	UILang      string                 `json:"ui_lang"`
	Languages   map[string]VoiceConfig `json:"languages"`
}

// Dir returns ~/.config/sayflow.
func Dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("home directory: %w", err)
	}
	return filepath.Join(home, ".config", "sayflow"), nil
}

// Path returns ~/.config/sayflow/config.json.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// ExpandPath expands a leading "~" to the user's home directory.
func ExpandPath(path string) (string, error) {
	if path == "~" {
		return os.UserHomeDir()
	}
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[2:]), nil
	}
	return path, nil
}

// ModelConfigPath returns the .onnx.json companion of a Piper .onnx model.
func ModelConfigPath(modelPath string) string {
	if strings.HasSuffix(modelPath, ".onnx.json") {
		return modelPath
	}
	if strings.HasSuffix(modelPath, ".onnx") {
		return modelPath + ".json"
	}
	return modelPath + ".onnx.json"
}

// SampleRateFromModel reads the sample rate from the .onnx.json file next to modelPath.
func SampleRateFromModel(modelPath string) (int, error) {
	configPath := ModelConfigPath(modelPath)
	data, err := os.ReadFile(configPath)
	if err != nil {
		return 0, fmt.Errorf("read %s: %w", configPath, err)
	}

	var meta struct {
		Audio struct {
			SampleRate int `json:"sample_rate"`
		} `json:"audio"`
		SampleRate int `json:"sample_rate"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		return 0, fmt.Errorf("parse %s: %w", configPath, err)
	}
	if meta.Audio.SampleRate > 0 {
		return meta.Audio.SampleRate, nil
	}
	if meta.SampleRate > 0 {
		return meta.SampleRate, nil
	}
	return 0, fmt.Errorf("no sample_rate found in %s", configPath)
}

// Default returns the default configuration. Already installed models in
// voices_dir are registered automatically so the application works out of the box.
func Default() Config {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	voicesDir := filepath.Join(home, ".local", "share", "piper-voices")
	cfg := Config{
		Speed:       0.85,
		BufferUS:    500000,
		PiperBin:    "/home/jam/.local/bin/piper",
		AplayBin:    "/usr/bin/aplay",
		VoicesDir:   voicesDir,
		DefaultLang: "es",
		Languages:   make(map[string]VoiceConfig),
	}

	entries, err := os.ReadDir(voicesDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".onnx") {
				continue
			}
			path := filepath.Join(voicesDir, entry.Name())
			lang := languageFromModelName(entry.Name())
			if lang == "" {
				continue
			}
			sr, err := SampleRateFromModel(path)
			if err != nil {
				sr = 22050
			}
			if _, exists := cfg.Languages[lang]; !exists {
				cfg.Languages[lang] = VoiceConfig{ModelPath: path, SampleRate: sr}
			}
		}
	}
	return cfg
}

// languageFromModelName extracts the ISO 639-1 family from names like es_ES-davefx-medium.onnx.
func languageFromModelName(name string) string {
	base := strings.TrimSuffix(name, ".onnx")
	parts := strings.FieldsFunc(base, func(r rune) bool { return r == '_' || r == '-' })
	if len(parts) == 0 {
		return ""
	}
	lang := strings.ToLower(parts[0])
	if len(lang) == 2 && lang[0] >= 'a' && lang[0] <= 'z' && lang[1] >= 'a' && lang[1] <= 'z' {
		return lang
	}
	return ""
}

// Load reads config.json, filling in defaults for any missing field.
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}
	cfg.normalize()
	return cfg, nil
}

func (c *Config) normalize() {
	if c.Speed <= 0 {
		c.Speed = 0.85
	}
	if c.BufferUS <= 0 {
		c.BufferUS = 500000
	}
	if c.PiperBin == "" {
		c.PiperBin = "/home/jam/.local/bin/piper"
	}
	if c.AplayBin == "" {
		c.AplayBin = "/usr/bin/aplay"
	}
	if c.VoicesDir == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			c.VoicesDir = filepath.Join(home, ".local", "share", "piper-voices")
		}
	}
	if expanded, err := ExpandPath(c.VoicesDir); err == nil {
		c.VoicesDir = expanded
	}
	if c.DefaultLang == "" {
		c.DefaultLang = "es"
	}
	c.UILang = strings.TrimSpace(c.UILang)
	if c.Languages == nil {
		c.Languages = make(map[string]VoiceConfig)
	}
	for lang, voice := range c.Languages {
		if voice.SampleRate <= 0 {
			if sr, err := SampleRateFromModel(voice.ModelPath); err == nil {
				voice.SampleRate = sr
				c.Languages[lang] = voice
			}
		}
	}
}

// Save writes the configuration atomically to ~/.config/sayflow/config.json.
func Save(cfg Config) error {
	cfg.normalize()
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	path := filepath.Join(dir, "config.json")
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("sync temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename config: %w", err)
	}
	return nil
}

// SortedLanguages returns the configured language codes in alphabetical order.
func (c Config) SortedLanguages() []string {
	codes := make([]string, 0, len(c.Languages))
	for code := range c.Languages {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}
