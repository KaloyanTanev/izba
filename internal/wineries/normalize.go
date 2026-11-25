// Package wineries holds winery name matching.
package wineries

import (
	"strings"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/KaloyanTanev/izba/internal/translit"
)

var legalForms = map[string]bool{}

func init() {
	for _, f := range strings.Fields("ltd eood ood ead ad et srl sarl sas sa gmbh kg ag spa sl llc inc co") {
		legalForms[f] = true
	}
}

// NormalizeProducerName reduces a producer name to a comparable key:
// transliterated, accent-free, case-folded, punctuation-free, with legal-form
// tokens dropped (unless that would leave nothing).
func NormalizeProducerName(name string) string {
	text := norm.NFKD.String(translit.ToLatin(name))
	text = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, text)
	text = strings.ReplaceAll(cases.Fold().String(text), ".", "")
	tokens := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	kept := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if !legalForms[t] {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		kept = tokens
	}
	return strings.Join(kept, " ")
}
