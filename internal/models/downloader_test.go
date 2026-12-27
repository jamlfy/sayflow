// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package models

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

// withTempHome isolates ~/.config/sayflow for cache tests.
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

func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

type fakeCatalog struct {
	server   *httptest.Server
	files    map[string][]byte
	requests sync.Map // path -> *int32
	broken   atomic.Bool
}

func (f *fakeCatalog) inc(path string) {
	v, _ := f.requests.LoadOrStore(path, new(int32))
	atomic.AddInt32(v.(*int32), 1)
}

func (f *fakeCatalog) count(path string) int32 {
	v, ok := f.requests.Load(path)
	if !ok {
		return 0
	}
	return atomic.LoadInt32(v.(*int32))
}

func newFakeCatalog(t *testing.T) *fakeCatalog {
	t.Helper()
	onnx := []byte("fake-onnx-model-bytes")
	configJSON := []byte(`{"audio":{"sample_rate":22050}}`)
	f := &fakeCatalog{
		files: map[string][]byte{
			"es/es_ES/test/medium/es_ES-test-medium.onnx":      onnx,
			"es/es_ES/test/medium/es_ES-test-medium.onnx.json": configJSON,
			"en/en_US/test/low/en_US-test-low.onnx":            []byte("en-onnx"),
			"en/en_US/test/low/en_US-test-low.onnx.json":       []byte(`{"audio":{"sample_rate":16000}}`),
		},
	}
	catalog := Catalog{
		"es_ES-test-medium": {
			Key:     "es_ES-test-medium",
			Name:    "test",
			Quality: "medium",
			Language: Language{
				Code: "es_ES", Family: "es", Region: "ES",
				NameEnglish: "Spanish", NameNative: "Español",
			},
			Files: map[string]FileInfo{
				"es/es_ES/test/medium/es_ES-test-medium.onnx":      {SizeBytes: int64(len(onnx)), MD5Digest: md5Hex(onnx)},
				"es/es_ES/test/medium/es_ES-test-medium.onnx.json": {SizeBytes: int64(len(configJSON)), MD5Digest: md5Hex(configJSON)},
				"es/es_ES/test/medium/MODEL_CARD":                  {SizeBytes: 10, MD5Digest: ""},
			},
		},
		"en_US-test-low": {
			Key:     "en_US-test-low",
			Name:    "test",
			Quality: "low",
			Language: Language{
				Code: "en_US", Family: "en", Region: "US",
				NameEnglish: "English", NameNative: "English",
			},
			Files: map[string]FileInfo{
				"en/en_US/test/low/en_US-test-low.onnx":      {SizeBytes: 7, MD5Digest: md5Hex([]byte("en-onnx"))},
				"en/en_US/test/low/en_US-test-low.onnx.json": {SizeBytes: 30, MD5Digest: md5Hex(configJSON)},
			},
		},
		"fr_FR-incomplete": {
			Key:      "fr_FR-incomplete",
			Language: Language{Code: "fr_FR", Family: "fr", NameEnglish: "French"},
			Files: map[string]FileInfo{
				"fr/fr_FR/incomplete/only.onnx": {SizeBytes: 100},
			},
		},
	}
	payload, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.inc(r.URL.Path)
		if f.broken.Load() {
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path == "/voices.json" {
			_, _ = w.Write(payload)
			return
		}
		data, ok := f.files[r.URL.Path[1:]]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(f.server.Close)

	oldCatalog, oldBase := CatalogURL, BaseURL
	CatalogURL = f.server.URL + "/voices.json"
	BaseURL = f.server.URL + "/"
	t.Cleanup(func() { CatalogURL, BaseURL = oldCatalog, oldBase })
	return f
}

func TestLoadCatalogAndCacheFallback(t *testing.T) {
	home := withTempHome(t)
	f := newFakeCatalog(t)

	cat, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if len(cat) != 3 {
		t.Fatalf("catalog length = %d, want 3", len(cat))
	}
	cache, err := CachePath()
	if err != nil {
		t.Fatal(err)
	}
	if cache != filepath.Join(home, ".config", "sayflow", "voices_cache.json") {
		t.Fatalf("CachePath = %q", cache)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Fatalf("cache not written: %v", err)
	}

	// Simulate Hugging Face being unreachable: cached copy must be used.
	f.broken.Store(true)
	cat2, err := LoadCatalog()
	if err != nil || len(cat2) != 3 {
		t.Fatalf("cached LoadCatalog = %d, %v; want 3, nil", len(cat2), err)
	}
}

func TestFamiliesAndVoices(t *testing.T) {
	withTempHome(t)
	newFakeCatalog(t)
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if got := Families(cat); !reflect.DeepEqual(got, []string{"en", "es", "fr"}) {
		t.Fatalf("Families = %v", got)
	}
	es := Voices(cat, "es")
	if len(es) != 1 || es[0].Key != "es_ES-test-medium" || es[0].Family != "es" ||
		es[0].OnnxRelPath == "" || es[0].ConfigRelPath == "" || es[0].OnnxSize != 21 {
		t.Fatalf("unexpected es voices: %+v", es)
	}
	all := Voices(cat, "*")
	if len(all) != 2 {
		t.Fatalf("Voices(*) = %d, want 2 (incomplete entry excluded)", len(all))
	}
}

func TestDownloadVoiceSuccessAndProgress(t *testing.T) {
	withTempHome(t)
	f := newFakeCatalog(t)
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	voice := Voices(cat, "es")[0]
	voicesDir := filepath.Join(t.TempDir(), "voices")

	var progresses []float64
	modelPath, sr, err := DownloadVoice(voice, voicesDir, func(pct float64) {
		progresses = append(progresses, pct)
	})
	if err != nil {
		t.Fatal(err)
	}
	if sr != 22050 {
		t.Fatalf("sample rate = %d, want 22050", sr)
	}
	if modelPath != filepath.Join(voicesDir, "es_ES-test-medium.onnx") {
		t.Fatalf("modelPath = %q", modelPath)
	}
	for _, suffix := range []string{"", ".json", ".part"} {
		p := modelPath + suffix
		if suffix == ".part" {
			if _, err := os.Stat(p); !os.IsNotExist(err) {
				t.Fatalf("leftover .part file: %s", p)
			}
			continue
		}
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(f.files[voice.OnnxRelPath+suffix]) {
			t.Fatalf("content mismatch for %s: %q", p, got)
		}
	}
	if len(progresses) == 0 || progresses[0] != 0 || progresses[len(progresses)-1] != 100 {
		t.Fatalf("unexpected progress trace: %v", progresses)
	}
	for i := 1; i < len(progresses); i++ {
		if progresses[i] < progresses[i-1] {
			t.Fatalf("progress decreased: %v", progresses)
		}
	}
}

func TestDownloadVoiceSkipsExistingFiles(t *testing.T) {
	withTempHome(t)
	f := newFakeCatalog(t)
	cat, _ := LoadCatalog()
	voice := Voices(cat, "es")[0]
	voicesDir := t.TempDir()
	for rel, data := range f.files {
		if err := os.WriteFile(filepath.Join(voicesDir, filepath.Base(rel)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var lastPct float64
	_, sr, err := DownloadVoice(voice, voicesDir, func(pct float64) { lastPct = pct })
	if err != nil || sr != 22050 || lastPct != 100 {
		t.Fatalf("DownloadVoice = %d, %v, progress %v", sr, err, lastPct)
	}
	onnxReq := f.count("/" + voice.OnnxRelPath)
	if onnxReq != 0 {
		t.Fatalf("expected no HTTP request for already present model, got %d", onnxReq)
	}
}

func TestDownloadVoiceAtomicFailure(t *testing.T) {
	withTempHome(t)
	f := newFakeCatalog(t)
	cat, _ := LoadCatalog()
	voice := Voices(cat, "es")[0]
	voicesDir := t.TempDir()

	// Wrong size served by the remote -> error and no final/.part files left.
	f.files[voice.OnnxRelPath] = []byte("too short")
	if _, _, err := DownloadVoice(voice, voicesDir, nil); err == nil {
		t.Fatal("expected error for size mismatch")
	}
	entries, err := os.ReadDir(voicesDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected empty dir after failed download, got %v, %v", entries, err)
	}

	// Checksum mismatch.
	f.files[voice.OnnxRelPath] = []byte("123456789012345678901") // 21 bytes, wrong MD5
	if _, _, err := DownloadVoice(voice, voicesDir, nil); err == nil {
		t.Fatal("expected error for MD5 mismatch")
	}
	entries, _ = os.ReadDir(voicesDir)
	if len(entries) != 0 {
		t.Fatalf("expected empty dir after checksum failure, got %v", entries)
	}
}

func TestDownloadVoiceInvalidVoice(t *testing.T) {
	if _, _, err := DownloadVoice(Voice{Key: "empty"}, t.TempDir(), nil); err == nil {
		t.Fatal("expected error for voice without files")
	}
}
