// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

// Package models fetches the official Piper voice catalog from Hugging Face
// and downloads .onnx / .onnx.json model files atomically with progress.
package models

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jamlfy/sayflow/internal/config"
)

// URLs are variables so tests can point them at a local HTTP server.
var (
	CatalogURL = "https://huggingface.co/rhasspy/piper-voices/resolve/main/voices.json"
	BaseURL    = "https://huggingface.co/rhasspy/piper-voices/resolve/main/"
)

var httpClient = &http.Client{
	Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
	},
}

// FileInfo describes one file in the Hugging Face catalog.
type FileInfo struct {
	SizeBytes int64  `json:"size_bytes"`
	MD5Digest string `json:"md5_digest"`
}

// Language holds the language metadata of a catalog entry.
type Language struct {
	Code           string `json:"code"`
	Family         string `json:"family"`
	Region         string `json:"region"`
	NameNative     string `json:"name_native"`
	NameEnglish    string `json:"name_english"`
	CountryEnglish string `json:"country_english"`
}

// Entry is a single voice in voices.json.
type Entry struct {
	Key      string              `json:"key"`
	Name     string              `json:"name"`
	Quality  string              `json:"quality"`
	Language Language            `json:"language"`
	Files    map[string]FileInfo `json:"files"`
}

// Catalog maps voice keys to their entries.
type Catalog map[string]Entry

// Voice is the flattened description used by the UI.
type Voice struct {
	Key           string
	Name          string
	Quality       string
	Family        string
	LangCode      string
	LangName      string
	OnnxRelPath   string
	ConfigRelPath string
	OnnxSize      int64
	ConfigSize    int64
	SizeBytes     int64
	OnnxMD5       string
	ConfigMD5     string
}

// CachePath returns ~/.config/sayflow/voices_cache.json.
func CachePath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "voices_cache.json"), nil
}

// LoadCatalog downloads the official catalog and stores it locally; if the
// network is unavailable it falls back to the cached copy.
func LoadCatalog() (Catalog, error) {
	cache, err := CachePath()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, CatalogURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			data, readErr := io.ReadAll(resp.Body)
			if readErr == nil {
				var catalog Catalog
				if jsonErr := json.Unmarshal(data, &catalog); jsonErr == nil && len(catalog) > 0 {
					_ = saveCache(cache, data)
					return catalog, nil
				}
			}
		}
	}
	if cached, cacheErr := os.ReadFile(cache); cacheErr == nil {
		var catalog Catalog
		if err := json.Unmarshal(cached, &catalog); err == nil {
			return catalog, nil
		}
	}
	if err != nil {
		return nil, fmt.Errorf("fetch catalog: %w", err)
	}
	return nil, fmt.Errorf("invalid catalog response (status %d)", resp.StatusCode)
}

func saveCache(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".voices-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Families returns the sorted unique language families available in the catalog.
func Families(c Catalog) []string {
	set := make(map[string]bool)
	for _, entry := range c {
		if f := strings.ToLower(strings.TrimSpace(entry.Language.Family)); f != "" {
			set[f] = true
		}
	}
	families := make([]string, 0, len(set))
	for f := range set {
		families = append(families, f)
	}
	sort.Strings(families)
	return families
}

// Voices returns voices filtered by family ("*" or "" means all families),
// sorted alphabetically by key.
func Voices(c Catalog, family string) []Voice {
	var result []Voice
	for _, entry := range c {
		if family != "" && family != "*" && !strings.EqualFold(entry.Language.Family, family) {
			continue
		}
		v := Voice{
			Key:      entry.Key,
			Name:     entry.Name,
			Quality:  entry.Quality,
			Family:   entry.Language.Family,
			LangCode: entry.Language.Code,
			LangName: entry.Language.NameEnglish,
		}
		for relPath, info := range entry.Files {
			if strings.HasSuffix(relPath, ".onnx.json") {
				v.ConfigRelPath = relPath
				v.ConfigMD5 = info.MD5Digest
				v.ConfigSize = info.SizeBytes
				v.SizeBytes += info.SizeBytes
			} else if strings.HasSuffix(relPath, ".onnx") {
				v.OnnxRelPath = relPath
				v.OnnxMD5 = info.MD5Digest
				v.OnnxSize = info.SizeBytes
				v.SizeBytes += info.SizeBytes
			}
		}
		if v.OnnxRelPath != "" && v.ConfigRelPath != "" {
			result = append(result, v)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Key < result[j].Key })
	return result
}

// DownloadVoice downloads both files of a voice into voicesDir and returns the
// local .onnx path and its sample rate. onProgress receives a percentage 0..100.
func DownloadVoice(v Voice, voicesDir string, onProgress func(float64)) (string, int, error) {
	if v.OnnxRelPath == "" || v.ConfigRelPath == "" {
		return "", 0, fmt.Errorf("voice %s has no .onnx / .onnx.json files", v.Key)
	}
	if err := os.MkdirAll(voicesDir, 0o755); err != nil {
		return "", 0, fmt.Errorf("create voices dir: %w", err)
	}
	if onProgress == nil {
		onProgress = func(float64) {}
	}
	onProgress(0)

	type fileJob struct {
		relPath  string
		destPath string
		size     int64
		md5      string
	}
	jobs := []fileJob{
		{v.OnnxRelPath, filepath.Join(voicesDir, filepath.Base(v.OnnxRelPath)), v.OnnxSize, v.OnnxMD5},
		{v.ConfigRelPath, filepath.Join(voicesDir, filepath.Base(v.ConfigRelPath)), v.ConfigSize, v.ConfigMD5},
	}
	if jobs[0].size <= 0 {
		jobs[0].size = v.SizeBytes
	}
	if jobs[1].size <= 0 {
		jobs[1].size = 8192
	}
	total := jobs[0].size + jobs[1].size
	var completed int64
	report := func(current int64) {
		if total > 0 {
			pct := float64(completed+current) / float64(total) * 100
			if pct > 100 {
				pct = 100
			}
			onProgress(pct)
		}
	}

	for _, job := range jobs {
		if job.size > 0 && alreadyPresent(job.destPath, job.size, job.md5) {
			completed += job.size
			report(0)
			continue
		}
		url := BaseURL + job.relPath
		err := downloadFile(url, job.destPath, job.size, func(written int64) {
			report(written)
		})
		if err != nil {
			return "", 0, fmt.Errorf("download %s: %w", job.relPath, err)
		}
		if job.md5 != "" {
			if sum, err := fileMD5(job.destPath); err != nil || sum != job.md5 {
				_ = os.Remove(job.destPath)
				return "", 0, fmt.Errorf("checksum mismatch for %s", job.destPath)
			}
		}
		completed += job.size
		report(0)
	}

	modelPath := jobs[0].destPath
	sampleRate, err := config.SampleRateFromModel(modelPath)
	if err != nil {
		return "", 0, fmt.Errorf("read sample rate: %w", err)
	}
	onProgress(100)
	return modelPath, sampleRate, nil
}

func alreadyPresent(path string, size int64, md5sum string) bool {
	st, err := os.Stat(path)
	if err != nil || st.IsDir() || size <= 0 || st.Size() != size {
		return false
	}
	if md5sum == "" {
		return true
	}
	sum, err := fileMD5(path)
	return err == nil && sum == md5sum
}

func fileMD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type progressReader struct {
	r     io.Reader
	onPos func(int64)
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	if n > 0 {
		p.onPos(int64(n))
	}
	return n, err
}

// downloadFile streams a URL to <dest>.part and atomically renames it on success.
func downloadFile(url, dest string, expectedSize int64, onBytes func(int64)) error {
	resp, err := httpClient.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", resp.Status)
	}

	part := dest + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	cleanup := func() {
		f.Close()
		_ = os.Remove(part)
	}
	src := io.Reader(resp.Body)
	if onBytes != nil {
		var written int64
		src = &progressReader{r: resp.Body, onPos: func(n int64) {
			written += n
			onBytes(written)
		}}
	}
	_, err = io.CopyBuffer(f, src, make([]byte, 128*1024))
	if err != nil {
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(part)
		return err
	}
	if expectedSize > 0 {
		if st, err := os.Stat(part); err != nil || st.Size() != expectedSize {
			_ = os.Remove(part)
			return fmt.Errorf("unexpected size: got %v, want %d", st, expectedSize)
		}
	}
	if err := os.Rename(part, dest); err != nil {
		_ = os.Remove(part)
		return err
	}
	return nil
}
