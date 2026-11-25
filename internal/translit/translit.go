// Package translit transliterates Cyrillic (Bulgarian Streamlined System) and
// Greek (ELOT 743) words to Latin. Other text is left unchanged.
package translit

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var bg = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ж': "zh",
	'з': "z", 'и': "i", 'й': "y", 'к': "k", 'л': "l", 'м': "m", 'н': "n",
	'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f",
	'х': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sht", 'ъ': "a",
	'ь': "y", 'ю': "yu", 'я': "ya",
}

var el = map[rune]string{
	'α': "a", 'β': "v", 'γ': "g", 'δ': "d", 'ε': "e", 'ζ': "z", 'η': "i",
	'θ': "th", 'ι': "i", 'κ': "k", 'λ': "l", 'μ': "m", 'ν': "n", 'ξ': "x",
	'ο': "o", 'π': "p", 'ρ': "r", 'σ': "s", 'ς': "s", 'τ': "t", 'υ': "y",
	'φ': "f", 'χ': "ch", 'ψ': "ps", 'ω': "o",
}

const greekVoiced = "αεηιουωβγδζλμνρ"

// ToLatin transliterates Cyrillic and Greek words; everything else is unchanged.
func ToLatin(s string) string {
	s = norm.NFC.String(s)
	var out strings.Builder
	var word []rune
	flush := func() {
		if len(word) > 0 {
			out.WriteString(wordToLatin(word))
			word = word[:0]
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) {
			word = append(word, r)
			continue
		}
		flush()
		out.WriteRune(r)
	}
	flush()
	return out.String()
}

func stripAccents(r rune) rune {
	for _, c := range norm.NFD.String(string(r)) {
		if !unicode.Is(unicode.Mn, c) {
			return c
		}
	}
	return r
}

func wordToLatin(word []rune) string {
	lowered := make([]rune, len(word))
	for i, r := range word {
		lowered[i] = unicode.ToLower(r)
	}
	var chunks []string
	switch {
	case allIn(lowered, func(r rune) bool { _, ok := bg[r]; return ok }):
		chunks = bulgarian(lowered)
	case allIn(lowered, func(r rune) bool { _, ok := el[stripAccents(r)]; return ok }):
		chunks = greek(lowered)
	default:
		return string(word)
	}
	// Chunk count equals source letter count, so case follows each source letter.
	allUpper := len(word) > 1
	for _, r := range word {
		if !unicode.IsUpper(r) {
			allUpper = false
			break
		}
	}
	if allUpper {
		return strings.ToUpper(strings.Join(chunks, ""))
	}
	var b strings.Builder
	for i, chunk := range chunks {
		if unicode.IsUpper(word[i]) && chunk != "" {
			b.WriteString(strings.ToUpper(chunk[:1]) + chunk[1:])
		} else {
			b.WriteString(chunk)
		}
	}
	return b.String()
}

func allIn(rs []rune, ok func(rune) bool) bool {
	for _, r := range rs {
		if !ok(r) {
			return false
		}
	}
	return true
}

func bulgarian(letters []rune) []string {
	chunks := make([]string, len(letters))
	for i, r := range letters {
		chunks[i] = bg[r]
	}
	if n := len(letters); n >= 2 && letters[n-2] == 'и' && letters[n-1] == 'я' {
		chunks[n-2], chunks[n-1] = "ia", ""
	}
	return chunks
}

func greek(in []rune) []string {
	letters := make([]rune, len(in))
	for i, r := range in {
		letters[i] = stripAccents(r)
	}
	chunks := make([]string, len(letters))
	n := len(letters)
	for i := 0; i < n; {
		c := letters[i]
		var next, after rune
		if i+1 < n {
			next = letters[i+1]
		}
		if i+2 < n {
			after = letters[i+2]
		}
		out, step := "", 2
		switch pair := string([]rune{c, next}); {
		case pair == "αυ" || pair == "ευ" || pair == "ηυ":
			if after != 0 && strings.ContainsRune(greekVoiced, after) {
				out = el[c] + "v"
			} else {
				out = el[c] + "f"
			}
		case pair == "ου":
			out = "ou"
		case pair == "μπ":
			out = pick(i, "b", "mp")
		case pair == "ντ":
			out = pick(i, "d", "nt")
		case pair == "γκ":
			out = pick(i, "g", "gk")
		case pair == "γγ":
			out = "ng"
		case pair == "γχ":
			out = "nch"
		default:
			out, step = el[c], 1
		}
		chunks[i] = out
		i += step
	}
	return chunks
}

func pick(i int, initial, medial string) string {
	if i == 0 {
		return initial
	}
	return medial
}
