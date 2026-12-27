// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package i18n

import (
	"path/filepath"
	"testing"
)

func TestSimplify(t *testing.T) {
	cases := map[string]string{
		"es_CO.UTF-8":      "es_CO",
		"en_US@euro":       "en_US",
		"fr_FR.UTF-8@euro": "fr_FR",
		"de":               "de",
		"C":                "",
		"POSIX":            "",
		"":                 "",
	}
	for in, want := range cases {
		if got := Simplify(in); got != want {
			t.Errorf("Simplify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectLanguage(t *testing.T) {
	t.Setenv("LANGUAGE", "fr:de")
	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "")
	t.Setenv("LANG", "es_CO.UTF-8")
	if got := DetectLanguage(""); got != "fr:de:es_CO" {
		t.Fatalf("DetectLanguage(auto) = %q, want fr:de:es_CO", got)
	}
	if got := DetectLanguage("pt_BR"); got != "pt_BR" {
		t.Fatalf("DetectLanguage(pt_BR) = %q", got)
	}
	t.Setenv("LANGUAGE", "")
	t.Setenv("LANG", "C")
	if got := DetectLanguage(""); got != "en" {
		t.Fatalf("DetectLanguage(C) = %q, want en", got)
	}
}

func TestCatalogTranslations(t *testing.T) {
	t.Setenv("SAYFLOW_LOCALES", filepath.Join("..", "..", "locale"))
	want := map[string]struct {
		settings string
		save     string
		voices1  string
		voices5  string
	}{
		"en": {"Settings", "Save", "1 voice available", "5 voices available"},
		"es": {"Configuración", "Guardar", "1 voz disponible", "5 voces disponibles"},
		"fr": {"Paramètres", "Enregistrer", "1 voix disponible", "5 voix disponibles"},
		"pt": {"Configurações", "Salvar", "1 voz disponível", "5 vozes disponíveis"},
		"de": {"Einstellungen", "Speichern", "1 Stimme verfügbar", "5 Stimmen verfügbar"},
	}
	for code, w := range want {
		Init(code)
		if got := T("Settings"); got != w.settings {
			t.Errorf("[%s] T(Settings) = %q, want %q", code, got, w.settings)
		}
		if got := T("Save"); got != w.save {
			t.Errorf("[%s] T(Save) = %q, want %q", code, got, w.save)
		}
		if got := N("%d voice available", "%d voices available", 1, 1); got != w.voices1 {
			t.Errorf("[%s] N(1) = %q, want %q", code, got, w.voices1)
		}
		if got := N("%d voice available", "%d voices available", 5, 5); got != w.voices5 {
			t.Errorf("[%s] N(5) = %q, want %q", code, got, w.voices5)
		}
	}
}

func TestLocaleFallbackAndFormatting(t *testing.T) {
	t.Setenv("SAYFLOW_LOCALES", filepath.Join("..", "..", "locale"))
	Init("es_CO.UTF-8")
	if got := T("Settings"); got != "Configuración" {
		t.Fatalf("es_CO fallback = %q, want Configuración", got)
	}
	if got := T("Language added: %s", "es"); got != "Idioma agregado: es" {
		t.Fatalf("formatted translation = %q", got)
	}
	if got := T("Registered language %q with:\n%s\n(%d Hz)", "es", "/tmp/es.onnx", 22050); got !=
		"Se registró el idioma \"es\" con:\n/tmp/es.onnx\n(22050 Hz)" {
		t.Fatalf("multiline translation = %q", got)
	}
	Init("xx_YY") // unknown locale -> English msgids as fallback
	if got := T("Settings"); got != "Settings" {
		t.Fatalf("unknown locale fallback = %q, want Settings", got)
	}
}

func TestAvailableLanguages(t *testing.T) {
	t.Setenv("SAYFLOW_LOCALES", filepath.Join("..", "..", "locale"))
	Init("")
	codes := AvailableLanguages()
	want := []string{"de", "en", "es", "fr", "pt"}
	if len(codes) != len(want) {
		t.Fatalf("AvailableLanguages = %v, want %v", codes, want)
	}
	for i, code := range want {
		if codes[i] != code {
			t.Fatalf("AvailableLanguages = %v, want %v", codes, want)
		}
	}
	if name := LanguageName("es"); name != "Español" {
		t.Fatalf("LanguageName(es) = %q", name)
	}
	if name := LanguageName("zz"); name != "zz" {
		t.Fatalf("LanguageName(zz) = %q", name)
	}
}
