// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

// Package i18n wraps GNU gettext catalogs for sayflow.
// English source strings are the msgids; translations live in
// locale/<lang>/LC_MESSAGES/sayflow.po (or .mo).
package i18n

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/leonelquinteros/gotext"
)

// Domain is the gettext textdomain used for sayflow catalogs.
const Domain = "sayflow"

var localeDir string

var languageNames = map[string]string{
	"en": "English",
	"es": "Español",
	"fr": "Français",
	"pt": "Português",
	"de": "Deutsch",
}

// T translates msgid, substituting vars using fmt.Printf syntax when provided.
func T(msg string, vars ...any) string {
	return gotext.Get(msg, vars...)
}

// N translates the singular/plural forms for count n.
func N(singular, plural string, n int, vars ...any) string {
	return gotext.GetN(singular, plural, n, vars...)
}

// Init configures gettext. If preferred is empty, the locale is detected from
// the environment following gettext's precedence (LANGUAGE, LC_ALL,
// LC_MESSAGES, LANG). It returns the effective colon-separated language list.
func Init(preferred string) string {
	localeDir = findLocaleDir()
	lang := DetectLanguage(preferred)
	gotext.Configure(localeDir, lang, Domain)
	return lang
}

// SetLanguage switches the active language at runtime ("" = auto).
func SetLanguage(lang string) string {
	return Init(lang)
}

// LocaleDir returns the directory containing the locale catalogs.
func LocaleDir() string {
	if localeDir == "" {
		localeDir = findLocaleDir()
	}
	return localeDir
}

// AvailableLanguages returns the sorted language codes with an installed catalog.
// English is always included because it is the source language.
func AvailableLanguages() []string {
	dir := LocaleDir()
	set := map[string]bool{"en": true}
	entries, err := os.ReadDir(dir)
	if err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			code := Simplify(e.Name())
			if code != "" && hasCatalog(dir, code) {
				set[code] = true
			}
		}
	}
	codes := make([]string, 0, len(set))
	for code := range set {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

// LanguageName returns the native name of a language code.
func LanguageName(code string) string {
	if name, ok := languageNames[strings.ToLower(code)]; ok {
		return name
	}
	return code
}

// DetectLanguage builds the colon-separated gettext language list from preferred
// or from the process environment.
func DetectLanguage(preferred string) string {
	if p := strings.TrimSpace(preferred); p != "" {
		return p
	}
	var all []string
	for _, key := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		for _, part := range strings.Split(os.Getenv(key), ":") {
			p := Simplify(part)
			if p != "" && !contains(all, p) {
				all = append(all, p)
			}
		}
	}
	if len(all) == 0 {
		return "en"
	}
	return strings.Join(all, ":")
}

// Simplify strips .encoding and @modifier from a POSIX locale string.
func Simplify(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '@'); i >= 0 {
		s = s[:i]
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	if s == "C" || s == "POSIX" || s == "" {
		return ""
	}
	return s
}

func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func findLocaleDir() string {
	var candidates []string
	if env := os.Getenv("SAYFLOW_LOCALES"); env != "" {
		candidates = append(candidates, env)
	}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "locale"))
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "locale"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidates = append(candidates, filepath.Join(home, ".local", "share", "locale"))
	}
	candidates = append(candidates, "/app/share/locale", "/usr/local/share/locale", "/usr/share/locale")

	for _, dir := range candidates {
		if hasCatalogs(dir) {
			return dir
		}
	}
	if len(candidates) > 0 {
		return candidates[0]
	}
	return "locale"
}

func hasCatalogs(dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() && hasCatalog(dir, Simplify(e.Name())) {
			return true
		}
	}
	return false
}

func hasCatalog(dir, code string) bool {
	for _, ext := range []string{"po", "mo"} {
		p := filepath.Join(dir, code, "LC_MESSAGES", Domain+"."+ext)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}
