package unlock

import (
	_ "embed"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/unicode/norm"
)

//go:embed opencc/TSCharacters.txt
var hanDictionary string

var hanForms, simplifiedHints = func() (map[rune]rune, map[rune]bool) {
	forms, simplified := make(map[rune]rune), make(map[rune]bool)
	for line := range strings.SplitSeq(hanDictionary, "\n") {
		key, values, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "\t")
		if !ok || utf8.RuneCountInString(key) != 1 {
			continue
		}
		first, _, _ := strings.Cut(values, " ")
		if utf8.RuneCountInString(first) != 1 {
			continue
		}
		from, _ := utf8.DecodeRuneInString(key)
		to, _ := utf8.DecodeRuneInString(first)
		if from != to {
			forms[from] = to
			simplified[to] = true
		}
	}
	// Some traditional inputs are already used as simplified forms of other
	// characters, e.g. 壞 → 坏, 坏 → 坯. Keep the simplified side stable.
	hints := make(map[rune]bool)
	encoder := japanese.ShiftJIS.NewEncoder()
	for r := range simplified {
		delete(forms, r)
		if _, err := encoder.String(string(r)); err != nil {
			hints[r] = true
		}
	}
	return forms, hints
}()

func hanKey(s string) string {
	return strings.Map(func(r rune) rune {
		if key, ok := hanForms[r]; ok {
			return key
		}
		return r
	}, s)
}

func kanaOrHangul(r rune) bool {
	return unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

func chineseHint(r rune) bool {
	return strings.ContainsRune("你妳您吗嗎", r) || simplifiedHints[r]
}

// Match each field independently: a Japanese song can have a localized artist credit.
// Never rewrite the display name, search terms, or kana-bearing text.
func sameCatalogueName(a, b string) bool {
	a = letters(strings.ToUpper(norm.NFKC.String(a)))
	b = letters(strings.ToUpper(norm.NFKC.String(b)))
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if strings.ContainsFunc(a, kanaOrHangul) || strings.ContainsFunc(b, kanaOrHangul) {
		return false
	}
	return (strings.ContainsFunc(a, chineseHint) || strings.ContainsFunc(b, chineseHint)) && hanKey(a) == hanKey(b)
}

// Require a full credit match, not a fuzzy or substring match after folding.
func sameCatalogueArtist(want []string, got string) bool {
	for _, name := range splitArtists(got) {
		for _, artist := range want {
			if sameCatalogueName(artist, name) {
				return true
			}
		}
	}
	return false
}
