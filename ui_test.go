// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"strings"
	"testing"
)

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
