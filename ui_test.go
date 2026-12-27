// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"

	fynelang "fyne.io/fyne/v2/lang"
)

func TestRegisterFyneTranslations(t *testing.T) {
	t.Setenv("LANGUAGE", "")
	t.Setenv("LC_ALL", "")
	t.Setenv("LANG", "es_CO.UTF-8")
	registerFyneTranslations()
	if got := fynelang.Localize("(Select one)"); got != "(Seleccionar uno)" {
		t.Fatalf("Fyne placeholder translation = %q, want %q", got, "(Seleccionar uno)")
	}
}

func TestTestPhrase(t *testing.T) {
	cases := map[string]string{
		"es":    "español",
		"es_ES": "español",
		"en":    "English",
		"fr":    "français",
		"pt":    "português",
		"de":    "Deutsch",
		"it":    "italiano",
		"ja":    "sayflow voice test",
	}
	for code, want := range cases {
		got := testPhrase(code)
		if !strings.Contains(got, want) {
			t.Errorf("testPhrase(%q) = %q, want it to contain %q", code, got, want)
		}
	}
}
