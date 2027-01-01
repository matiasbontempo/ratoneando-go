// Package inflation works out how much prices changed in a month, from the recorded ones. It knows
// nothing about the database or the scrapers: it works on plain prices, so every rule can be tested.
// See docs/specs/price-history-and-index.md, Part B.
package inflation

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Sources are the Argentine supermarkets the index follows, and who owns each one: the three of the
// same group change their prices together, so they count as one.
var Sources = map[string]string{
	"carrefour": "carrefour",
	"diaonline": "diaonline",
	"masonline": "masonline",
	"disco":     "cencosud",
	"jumbo":     "cencosud",
	"vea":       "cencosud",
}

//go:embed basket.json
var basketFile []byte

// pattern is a regular expression for a plain name: lower case, without accents or symbols.
type pattern struct{ *regexp.Regexp }

func (p *pattern) UnmarshalJSON(data []byte) (err error) {
	var text string
	if err = json.Unmarshal(data, &text); err != nil {
		return err
	}
	p.Regexp, err = regexp.Compile(text)
	return err
}

// kind is a kind of product: whatever matches, unless it also matches what is excluded.
type kind struct {
	Name    string  `json:"name"`
	Match   pattern `json:"match"`
	Exclude pattern `json:"exclude"`
	// Share fixes how much it weighs in its group. The rest share what is left in equal parts.
	Share float64 `json:"share"`

	// Only in the Ratón: its share of the searches from October to December 2026, which stays fixed so
	// that the index never moves because of what people search, and the sizes that count.
	Weight float64 `json:"weight"`
	Unit   string  `json:"unit"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

func (k kind) matches(plain string) bool {
	return k.Match.MatchString(plain) && (k.Exclude.Regexp == nil || !k.Exclude.MatchString(plain))
}

func (k kind) hasSize(p Product) bool {
	return p.Unit == k.Unit && p.Size >= k.Min && p.Size <= k.Max
}

// group is one of the groups of food INDEC publishes, with its weight in the national index.
type group struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
	Items  []kind  `json:"items"`
}

var basket = func() (b struct {
	Raton []kind  `json:"raton"`
	Food  []group `json:"food"`
}) {
	if err := json.Unmarshal(basketFile, &b); err != nil {
		panic("inflation/basket.json: " + err.Error())
	}
	return b
}()

// plainName leaves only lower case letters without accents, digits and the signs a size can have.
func plainName(name string) string {
	var plain strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(name)) {
		switch {
		case r > unicode.MaxASCII: // the accent of the letter before it
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '%', r == ',', r == '.':
			plain.WriteRune(r)
		default:
			plain.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(plain.String()), " ")
}
