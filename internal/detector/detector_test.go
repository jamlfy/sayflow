// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

package detector

import (
	"reflect"
	"testing"

	"github.com/abadojack/whatlanggo"
)

func TestNormalizeCode(t *testing.T) {
	cases := map[string]string{
		"es":       "es",
		"ES":       "es",
		"es_ES":    "es",
		"pt-BR":    "pt",
		"spa":      "spa",
		"zh_CN":    "zh",
		"en@latin": "en",
		"no":       "nb",
		"":         "",
		"  fr  ":   "fr",
	}
	for in, want := range cases {
		if got := NormalizeCode(in); got != want {
			t.Errorf("NormalizeCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookupLangAndSupportedCodes(t *testing.T) {
	if lang, ok := LookupLang("es"); !ok || lang != whatlanggo.Spa {
		t.Errorf("LookupLang(es) = %v, %v", lang, ok)
	}
	if lang, ok := LookupLang("spa"); !ok || lang != whatlanggo.Spa {
		t.Errorf("LookupLang(spa) = %v, %v", lang, ok)
	}
	if _, ok := LookupLang("xx"); ok {
		t.Error("LookupLang(xx) should not resolve")
	}
	codes := SupportedCodes()
	for _, want := range []string{"es", "en", "fr", "pt", "de", "zh", "nb"} {
		found := false
		for _, c := range codes {
			if c == want {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("SupportedCodes missing %q", want)
		}
	}
}

func TestCleanText(t *testing.T) {
	raw := "Línea con salto\r\nde línea y guion partido: extraor-\ndinario. \u00ad\ufb01el \u200b\n\n\n" +
		"Segundo párrafo\tcon   espacios.\x00"
	got := CleanText(raw)
	want := "Línea con salto de línea y guion partido: extraordinario. fiel\n\nSegundo párrafo con espacios."
	if got != want {
		t.Fatalf("CleanText =\n%q\nwant\n%q", got, want)
	}
}

func TestSplitSentences(t *testing.T) {
	input := "Primera oración. Segunda: con dos puntos; y otra más! ¿Y esta pregunta?\n\n" +
		"El número 3.14 no corta. El Sr. García llegó. Última sin punto"
	got := SplitSentences(CleanText(input))
	want := []string{
		"Primera oración.",
		"Segunda:",
		"con dos puntos;",
		"y otra más!",
		"¿Y esta pregunta?",
		"El número 3.14 no corta.",
		"El Sr. García llegó.",
		"Última sin punto.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SplitSentences =\n%v\nwant\n%v", got, want)
	}
	if empty := SplitSentences(""); len(empty) != 0 {
		t.Fatalf("SplitSentences(empty) = %v", empty)
	}
}

func TestSegmentTextGroupsByLanguage(t *testing.T) {
	raw := "Hola, esto está en español. Otra frase en español.\n" +
		"Hello, this sentence is in English! And this one too.\n" +
		"Volvemos al español para cerrar."
	segments := SegmentText(raw, []string{"es", "en"}, "es")
	want := []Segment{
		{Lang: "es", Text: "Hola, esto está en español. Otra frase en español."},
		{Lang: "en", Text: "Hello, this sentence is in English! And this one too."},
		{Lang: "es", Text: "Volvemos al español para cerrar."},
	}
	if !reflect.DeepEqual(segments, want) {
		t.Fatalf("SegmentText =\n%+v\nwant\n%+v", segments, want)
	}
}

func TestSegmentTextSingleLanguageWhitelist(t *testing.T) {
	raw := "Hola en español. Hello in English."
	segments := SegmentText(raw, []string{"es"}, "es")
	if len(segments) != 1 || segments[0].Lang != "es" {
		t.Fatalf("expected single es segment, got %+v", segments)
	}
}

func TestSegmentTextFallbackAndEmpty(t *testing.T) {
	if segs := SegmentText("   \n\n  ", []string{"es"}, "es"); segs != nil {
		t.Fatalf("expected nil for empty text, got %+v", segs)
	}
	// When detection cannot identify any whitelisted language and defaultLang
	// is not configured, the first configured language is used.
	segments := SegmentText("12345 !!!", []string{"fr", "es"}, "de")
	if len(segments) != 1 || segments[0].Lang != "fr" {
		t.Fatalf("expected fallback to first configured language, got %+v", segments)
	}
	// No configured languages uses defaultLang directly.
	segments = SegmentText("Hola mundo.", nil, "es")
	if len(segments) != 1 || segments[0].Lang != "es" {
		t.Fatalf("expected defaultLang fallback, got %+v", segments)
	}
}
