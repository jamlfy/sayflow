// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

func withTempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	old, had := os.LookupEnv("HOME")
	if err := os.Setenv("HOME", home); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had {
			_ = os.Setenv("HOME", old)
		} else {
			_ = os.Unsetenv("HOME")
		}
	})
	return home
}

func writeModel(t *testing.T, dir, name string, rate int) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	model := filepath.Join(dir, name)
	if err := os.WriteFile(model, []byte("onnx"), 0o644); err != nil {
		t.Fatal(err)
	}
	meta := `{"audio":{"sample_rate":` + strconv.Itoa(rate) + `}}`
	if err := os.WriteFile(model+".json", []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	return model
}

func TestExpandPath(t *testing.T) {
	home := withTempHome(t)
	cases := map[string]string{
		"~":          home,
		"~/voices":   filepath.Join(home, "voices"),
		"/opt/model": "/opt/model",
		"relative":   "relative",
	}
	for in, want := range cases {
		got, err := ExpandPath(in)
		if err != nil {
			t.Fatalf("ExpandPath(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("ExpandPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestModelConfigPath(t *testing.T) {
	cases := map[string]string{
		"/tmp/es.onnx":      "/tmp/es.onnx.json",
		"/tmp/es.onnx.json": "/tmp/es.onnx.json",
		"/tmp/es":           "/tmp/es.onnx.json",
	}
	for in, want := range cases {
		if got := ModelConfigPath(in); got != want {
			t.Errorf("ModelConfigPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSampleRateFromModel(t *testing.T) {
	dir := t.TempDir()
	model := writeModel(t, dir, "es_ES-test.onnx", 22050)
	sr, err := SampleRateFromModel(model)
	if err != nil || sr != 22050 {
		t.Fatalf("SampleRateFromModel = %d, %v; want 22050, nil", sr, err)
	}

	// Top-level sample_rate fallback.
	top := filepath.Join(dir, "top.onnx.json")
	if err := os.WriteFile(top, []byte(`{"sample_rate":16000}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sr, err = SampleRateFromModel(filepath.Join(dir, "top.onnx"))
	if err != nil || sr != 16000 {
		t.Fatalf("top-level sample rate = %d, %v; want 16000, nil", sr, err)
	}

	if _, err := SampleRateFromModel(filepath.Join(dir, "missing.onnx")); err == nil {
		t.Error("expected error for missing .onnx.json")
	}
	bad := filepath.Join(dir, "bad.onnx.json")
	if err := os.WriteFile(bad, []byte(`{"audio":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SampleRateFromModel(filepath.Join(dir, "bad.onnx")); err == nil {
		t.Error("expected error for missing sample_rate field")
	}
	if err := os.WriteFile(bad, []byte(`not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SampleRateFromModel(filepath.Join(dir, "bad.onnx")); err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestDefaultDiscoversVoices(t *testing.T) {
	home := withTempHome(t)
	voicesDir := filepath.Join(home, ".local", "share", "piper-voices")
	esModel := writeModel(t, voicesDir, "es_ES-davefx-medium.onnx", 22050)
	enModel := writeModel(t, voicesDir, "en_US-lessac-low.onnx", 16000)

	cfg := Default()
	if cfg.Speed != 0.85 || cfg.BufferUS != 500000 || cfg.DefaultLang != "es" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.PiperBin != "/home/jam/.local/bin/piper" || cfg.AplayBin != "/usr/bin/aplay" {
		t.Fatalf("unexpected binary defaults: %+v", cfg)
	}
	if cfg.VoicesDir != voicesDir {
		t.Fatalf("VoicesDir = %q, want %q", cfg.VoicesDir, voicesDir)
	}
	want := map[string]VoiceConfig{
		"es": {ModelPath: esModel, SampleRate: 22050},
		"en": {ModelPath: enModel, SampleRate: 16000},
	}
	if !reflect.DeepEqual(cfg.Languages, want) {
		t.Fatalf("Languages = %+v, want %+v", cfg.Languages, want)
	}
}

func TestSaveLoadRoundtrip(t *testing.T) {
	home := withTempHome(t)
	cfg := Default()
	cfg.Speed = 1.35
	cfg.BufferUS = 250000
	cfg.UILang = "fr"
	cfg.Languages = map[string]VoiceConfig{
		"fr": {ModelPath: filepath.Join(home, "fr.onnx"), SampleRate: 22050},
		"es": {ModelPath: filepath.Join(home, "es.onnx"), SampleRate: 16000},
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".config", "sayflow", "config.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config file not created: %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Speed != cfg.Speed || got.BufferUS != cfg.BufferUS || got.DefaultLang != cfg.DefaultLang || got.UILang != "fr" {
		t.Fatalf("loaded config mismatch: %+v", got)
	}
	if !reflect.DeepEqual(got.Languages, cfg.Languages) {
		t.Fatalf("loaded languages = %+v, want %+v", got.Languages, cfg.Languages)
	}
	if !reflect.DeepEqual(got.SortedLanguages(), []string{"es", "fr"}) {
		t.Fatalf("SortedLanguages = %v", got.SortedLanguages())
	}
}

func TestLoadMissingAndPartialAndCorrupt(t *testing.T) {
	home := withTempHome(t)
	// Missing file returns defaults.
	cfg, err := Load()
	if err != nil || cfg.Speed != 0.85 {
		t.Fatalf("Load missing = %+v, %v", cfg, err)
	}

	dir := filepath.Join(home, ".config", "sayflow")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"speed":1.2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Speed != 1.2 || cfg.BufferUS != 500000 || cfg.Languages == nil || cfg.AplayBin != "/usr/bin/aplay" {
		t.Fatalf("partial config not merged with defaults: %+v", cfg)
	}

	if err := os.WriteFile(path, []byte(`{invalid`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Error("expected error for corrupt config")
	}
}
