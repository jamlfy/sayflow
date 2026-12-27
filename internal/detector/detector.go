// Copyright 2026 sayflow contributors
// SPDX-License-Identifier: Apache-2.0

// Package detector cleans text, splits it into sentences and groups consecutive
// sentences by language using whatlanggo restricted to the configured languages.
package detector

import (
	"sort"
	"strings"
	"unicode"

	"github.com/abadojack/whatlanggo"
)

// Segment is a contiguous run of text spoken with a single voice model.
type Segment struct {
	Lang string
	Text string
}

var (
	codeToLang map[string]whatlanggo.Lang
	langToCode map[whatlanggo.Lang]string
)

var aliases = map[string]string{
	"no": "nb",
	"nb": "nb",
	"nn": "nn",
	"iw": "he",
	"cn": "zh",
}

var abbreviations = map[string]bool{
	"sr": true, "sra": true, "srta": true, "dr": true, "dra": true,
	"prof": true, "profa": true, "ing": true, "lic": true, "ej": true,
	"etc": true, "p": true, "pp": true, "n": true, "nº": true, "no": true,
	"mr": true, "mrs": true, "ms": true, "st": true, "vs": true,
	"fig": true, "cap": true, "vol": true, "ed": true, "pag": true,
}

func init() {
	codeToLang = make(map[string]whatlanggo.Lang)
	langToCode = make(map[whatlanggo.Lang]string)
	for lang := whatlanggo.Afr; lang <= whatlanggo.Zul; lang++ {
		short := strings.ToLower(lang.Iso6391())
		full := strings.ToLower(lang.Iso6393())
		if short != "" {
			codeToLang[short] = lang
			langToCode[lang] = short
		}
		if full != "" {
			codeToLang[full] = lang
		}
	}
}

// NormalizeCode converts a language code such as "es_ES" or "spa" into a short
// ISO 639-1 code understood by whatlanggo ("es").
func NormalizeCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" {
		return ""
	}
	if i := strings.IndexAny(code, "_-@"); i >= 0 {
		code = code[:i]
	}
	if alias, ok := aliases[code]; ok {
		code = alias
	}
	return code
}

// LookupLang resolves a language code to its whatlanggo.Lang value.
func LookupLang(code string) (whatlanggo.Lang, bool) {
	lang, ok := codeToLang[NormalizeCode(code)]
	return lang, ok
}

// SupportedCodes returns the sorted ISO 639-1 codes recognized by whatlanggo.
func SupportedCodes() []string {
	set := make(map[string]bool)
	for _, lang := range langToCode {
		if len(lang) == 2 {
			set[lang] = true
		}
	}
	codes := make([]string, 0, len(set)+1)
	for code := range set {
		codes = append(codes, code)
	}
	// Common aliases accepted by NormalizeCode.
	for _, alias := range []string{"no", "iw", "cn"} {
		if _, ok := set[alias]; !ok {
			codes = append(codes, alias)
		}
	}
	sort.Strings(codes)
	return codes
}

// CleanText removes PDF line-wrap artifacts while keeping paragraph boundaries
// (separated by "\n\n") so that paragraph pauses are preserved.
func CleanText(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	raw = strings.ReplaceAll(raw, "\u00ad", "") // soft hyphen
	raw = strings.ReplaceAll(raw, "\ufeff", "") // BOM
	raw = strings.ReplaceAll(raw, "\u200b", "") // zero-width space
	raw = strings.ReplaceAll(raw, "\u200c", "")
	raw = strings.ReplaceAll(raw, "\u200d", "")

	replacer := strings.NewReplacer(
		"\ufb01", "fi", "\ufb02", "fl",
		"\ufb00", "ff", "\ufb03", "ffi", "\ufb04", "ffl",
	)
	raw = replacer.Replace(raw)

	// Strip remaining control characters, keeping newlines and tabs.
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r == '\n' || r == '\t' || unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}
	raw = b.String()

	// Rejoin hyphenated words broken across PDF lines: "extraor-\ndinario" -> "extraordinario".
	lines := strings.Split(raw, "\n")
	for i := 0; i < len(lines)-1; i++ {
		left := strings.TrimRight(lines[i], " \t")
		right := strings.TrimLeft(lines[i+1], " \t")
		if strings.HasSuffix(left, "-") && right != "" {
			lRunes := []rune(left)
			rRunes := []rune(right)
			if len(lRunes) >= 2 && len(rRunes) >= 1 &&
				unicode.IsLetter(lRunes[len(lRunes)-2]) && unicode.IsLower(rRunes[0]) {
				lines[i] = strings.TrimRight(string(lRunes[:len(lRunes)-1])+right, " \t")
				lines[i+1] = ""
			}
		}
	}

	// Clean each line and rebuild paragraphs, keeping blank lines as "\n\n".
	var out strings.Builder
	blankRun := 0
	first := true
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			blankRun++
			continue
		}
		if !first {
			if blankRun > 0 {
				out.WriteString("\n\n")
			} else {
				out.WriteByte(' ')
			}
		}
		out.WriteString(line)
		first = false
		blankRun = 0
	}
	return strings.TrimSpace(out.String())
}

// SplitSentences splits cleaned text into sentences at . ! ? : ; while keeping
// the delimiter attached and respecting decimals and common abbreviations.
func SplitSentences(cleaned string) []string {
	var sentences []string
	for _, paragraph := range strings.Split(cleaned, "\n\n") {
		paragraph = strings.Join(strings.Fields(strings.ReplaceAll(paragraph, "\n", " ")), " ")
		if paragraph == "" {
			continue
		}
		runes := []rune(paragraph)
		start := 0
		for i := 0; i < len(runes); i++ {
			r := runes[i]
			if !isSentenceEnd(r) {
				continue
			}
			// Decimal separator (3.14), not a sentence boundary.
			if r == '.' && i > 0 && i+1 < len(runes) &&
				unicode.IsDigit(runes[i-1]) && unicode.IsDigit(runes[i+1]) {
				continue
			}
			// Ellipsis: consume consecutive dots and treat as one boundary.
			end := i
			if r == '.' {
				for end+1 < len(runes) && runes[end+1] == '.' {
					end++
				}
			}
			// Include closing quotes / brackets after the punctuation.
			for end+1 < len(runes) && isClosing(runes[end+1]) {
				end++
			}
			// Skip abbreviations such as "Sr." or "etc." when followed by more text.
			if r == '.' && end+1 < len(runes) && isAbbreviation(runes[start:end+1]) {
				continue
			}
			s := strings.TrimSpace(string(runes[start : end+1]))
			if s != "" {
				sentences = append(sentences, s)
			}
			i = end
			start = end + 1
		}
		if tail := strings.TrimSpace(string(runes[start:])); tail != "" {
			// Give the last sentence of a paragraph terminal punctuation so the
			// voice model inserts a natural paragraph pause.
			if !strings.HasSuffix(tail, ".") && !strings.HasSuffix(tail, "!") &&
				!strings.HasSuffix(tail, "?") && !strings.HasSuffix(tail, ":") &&
				!strings.HasSuffix(tail, ";") {
				tail += "."
			}
			sentences = append(sentences, tail)
		}
	}
	return sentences
}

func isSentenceEnd(r rune) bool {
	return r == '.' || r == '!' || r == '?' || r == ':' || r == ';'
}

func isClosing(r rune) bool {
	switch r {
	case ')', ']', '}', '"', '\'', '»', '”', '’':
		return true
	}
	return false
}

func isAbbreviation(segment []rune) bool {
	// Skip the trailing sentence punctuation and any closing brackets/quotes.
	end := len(segment) - 2
	for end >= 0 && !unicode.IsLetter(segment[end]) && !unicode.IsDigit(segment[end]) {
		end--
	}
	start := end
	for start >= 0 && unicode.IsLetter(segment[start]) {
		start--
	}
	if start == end {
		return false
	}
	word := strings.ToLower(string(segment[start+1 : end+1]))
	return abbreviations[word]
}

// SegmentText cleans raw text, detects the language of each sentence using only
// the configured languages and merges consecutive sentences of the same language.
// If no configured language can be detected, defaultLang is used.
func SegmentText(raw string, languages []string, defaultLang string) []Segment {
	cleaned := CleanText(raw)
	if cleaned == "" {
		return nil
	}
	sentences := SplitSentences(cleaned)
	if len(sentences) == 0 {
		return nil
	}

	opts, backMap := buildWhitelist(languages)
	fallback := resolveFallback(languages, defaultLang)

	var result []Segment
	for _, sentence := range sentences {
		lang := fallback
		if len(opts.Whitelist) == 1 {
			for _, key := range backMap {
				lang = key
			}
		} else if len(opts.Whitelist) > 1 {
			info := whatlanggo.DetectWithOptions(sentence, opts)
			if key, ok := backMap[info.Lang]; ok {
				lang = key
			}
		}
		if n := len(result); n > 0 && result[n-1].Lang == lang {
			result[n-1].Text += " " + sentence
		} else {
			result = append(result, Segment{Lang: lang, Text: sentence})
		}
	}
	return result
}

func buildWhitelist(languages []string) (whatlanggo.Options, map[whatlanggo.Lang]string) {
	opts := whatlanggo.Options{Whitelist: make(map[whatlanggo.Lang]bool)}
	back := make(map[whatlanggo.Lang]string)
	for _, key := range languages {
		lang, ok := LookupLang(key)
		if !ok {
			continue
		}
		opts.Whitelist[lang] = true
		back[lang] = key
	}
	return opts, back
}

func resolveFallback(languages []string, defaultLang string) string {
	for _, key := range languages {
		if NormalizeCode(key) == NormalizeCode(defaultLang) {
			return key
		}
	}
	if len(languages) > 0 {
		return languages[0]
	}
	return defaultLang
}
