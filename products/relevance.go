package products

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/lithammer/fuzzysearch/fuzzy"
	"golang.org/x/text/unicode/norm"
)

const (
	// A query word shorter than this has to match a whole word: "te" must not match "tela".
	minPrefixLength = 4

	// Typos are only forgiven in words at least this long, and one more letter in the long ones.
	minTypoLength     = 5
	minLongTypoLength = 8

	// How many words of a name can be written as one: "Coca Cola Zero".
	maxJoinedWords = 3

	// Share of the results a category (or a kind of product) needs to count as what people are looking for.
	relevantShare = 0.2

	// Share of the results that has to start with a word of the query for it to be the name of a product
	// ("asado", "leche"). Below that it is probably a brand ("coca cola"), and names start with something else.
	productNameShare = 0.5
)

var (
	barcode = regexp.MustCompile(`^\d{8,14}$`)

	// Numbers keep their decimals and percent sign, everything else is split into letters.
	tokenRegex = regexp.MustCompile(`\d+(?:[.,]\d+)?%?|\p{L}+`)

	// Words that say nothing about the product. "sin" and "con" are not here: "sin sal" is not "sal".
	stopwords = map[string]bool{
		"a": true, "al": true, "de": true, "del": true, "e": true, "el": true, "en": true, "la": true, "las": true,
		"los": true, "o": true, "para": true, "por": true, "u": true, "un": true, "una": true, "x": true, "y": true,
	}

	// The same brand, with a number in some stores and in letters in others.
	sevenUp = regexp.MustCompile(`\bseven[\s-]*up\b`)

	// Every way of writing a size, as grams or millilitres.
	sizeUnits = map[string]struct {
		unit   string
		factor float64
	}{
		"g": {"g", 1}, "gr": {"g", 1}, "grs": {"g", 1}, "gramo": {"g", 1}, "gramos": {"g", 1},
		"k": {"g", 1000}, "kg": {"g", 1000}, "kgs": {"g", 1000}, "kilo": {"g", 1000}, "kilos": {"g", 1000},
		"ml": {"ml", 1}, "mls": {"ml", 1}, "cc": {"ml", 1},
		"l": {"ml", 1000}, "lt": {"ml", 1000}, "lts": {"ml", 1000}, "litro": {"ml", 1000}, "litros": {"ml", 1000},
	}

	// Departments that are not food or drinks, by words in the name of the department.
	departments = []struct {
		kind  string
		words []string
	}{
		{"mascotas", []string{"mascota"}},
		{"bebe", []string{"bebe"}},
		{"limpieza", []string{"limpieza"}},
		{"perfumeria", []string{"perfumeria", "farmacia", "belleza", "personal"}},
		{"hogar", []string{
			"hogar", "bazar", "electro", "tecnologia", "libre", "textil", "juguete", "jugueteria", "ferreteria",
			"automotor", "auto", "deporte", "libreria", "mueble", "indumentaria", "jardin", "herramienta", "ropa",
		}},
	}
)

// text is a query or a product name, ready to be compared.
type text struct {
	words   []string // in order, without stopwords or sizes
	sizes   []string // "1000g", "500ml"
	numbers []string // the numbers of those sizes, as written: people also search "manteca 200"
	joined  []string // two or three words in a row as one, stopwords too: "cocacola", "laserenisima"
}

func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) || r == '\'' || r == '’' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func parse(s string) text {
	var out text
	tokens := tokenRegex.FindAllString(sevenUp.ReplaceAllString(fold(s), "7 up"), -1)
	for i := range tokens {
		for last := i + 1; last < len(tokens) && last < i+maxJoinedWords; last++ {
			out.joined = append(out.joined, strings.Join(tokens[i:last+1], ""))
		}
	}
	for i := 0; i < len(tokens); i++ {
		token := tokens[i]
		if !unicode.IsDigit(rune(token[0])) {
			if !stopwords[token] {
				out.words = append(out.words, token)
			}
			continue
		}

		number := strings.ReplaceAll(token, ",", ".")
		if i+1 < len(tokens) {
			if size, ok := sizeUnits[tokens[i+1]]; ok {
				if value, err := strconv.ParseFloat(number, 64); err == nil {
					rounded := math.Round(value * size.factor)
					out.sizes = append(out.sizes, strconv.FormatFloat(rounded, 'f', -1, 64)+size.unit)
					out.numbers = append(out.numbers, number)
					i++
					continue
				}
			}
		}
		out.words = append(out.words, number)
	}
	return out
}

func isNumber(word string) bool {
	return word != "" && unicode.IsDigit(rune(word[0]))
}

// base drops what does not change the product: the plural and the diminutive of "galletitas".
func base(word string) string {
	if len(word) > 3 {
		word = strings.TrimSuffix(word, "s")
	}
	if n := len(word); n > 6 && (strings.HasSuffix(word, "ita") || strings.HasSuffix(word, "ito")) {
		word = word[:n-3] + word[n-1:]
	}
	return word
}

func sameWord(a, b string) bool {
	if a == b {
		return true
	}
	if isNumber(a) || isNumber(b) {
		return false
	}
	a, b = base(a), base(b)
	return a == b || a+"e" == b || a == b+"e" // jabón, jabones
}

func exactly(a, b string) bool { return a == b }

func matchesWord(query, word string) bool {
	if sameWord(query, word) {
		return true
	}
	return len(query) >= minPrefixLength && !isNumber(query) && strings.HasPrefix(word, query)
}

func resembles(query, word string) bool {
	if isNumber(query) || isNumber(word) || len(query) < minTypoLength {
		return false
	}
	allowed := 1
	if len(query) >= minLongTypoLength {
		allowed = 2
	}
	return fuzzy.LevenshteinDistance(base(query), base(word)) <= allowed
}

// has tells if a word of the query is in a name.
func (t text) has(query string, match func(string, string) bool) bool {
	return hasWord(t.words, query, match) || hasWord(t.numbers, query, match) || hasWord(t.joined, query, sameWord)
}

// matches tells which words of the query are in a name. A brand can be together in one and apart in the other: in
// "casan crem" the two words are in "Casancrem".
func (t text) matches(query text, match func(string, string) bool) []bool {
	found := make([]bool, len(query.words))
	for i, word := range query.words {
		if t.has(word, match) {
			found[i] = true
		}
		if i > 0 && hasWord(t.words, query.words[i-1]+word, sameWord) {
			found[i-1], found[i] = true, true
		}
	}
	return found
}

func hasWord(words []string, query string, match func(string, string) bool) bool {
	for _, word := range words {
		if match(query, word) {
			return true
		}
	}
	return false
}

// Filter keeps the products that have every word of the query in their name, in any order. A word that no store
// knows is taken as a typo. A barcode is compared with the barcode of the product.
func Filter(productsList []Schema, query string) []Schema {
	query = strings.TrimSpace(query)
	filtered := []Schema{}

	if barcode.MatchString(query) {
		for _, product := range productsList {
			if product.Name != "" && product.hasBarcode(query) {
				filtered = append(filtered, product)
			}
		}
		return filtered
	}

	terms := parse(query)
	if len(terms.words) == 0 && len(terms.sizes) == 0 {
		return filtered
	}

	names := make([]text, len(productsList))
	for i, product := range productsList {
		names[i] = parse(product.Name)
	}

	found := make([][]bool, len(names))
	known := make([]bool, len(terms.words))
	for i, name := range names {
		found[i] = name.matches(terms, matchesWord)
		for j := range known {
			known[j] = known[j] || found[i][j]
		}
	}

next:
	for i, product := range productsList {
		if product.Name == "" {
			continue
		}
		for j, word := range terms.words {
			if !found[i][j] && (known[j] || !names[i].has(word, resembles)) {
				continue next
			}
		}
		for _, size := range terms.sizes {
			if !hasWord(names[i].sizes, size, exactly) {
				continue next
			}
		}
		filtered = append(filtered, product)
	}
	return filtered
}

func (p Schema) hasBarcode(code string) bool {
	for _, ean := range p.Barcodes {
		if strings.TrimLeft(ean, "0") == strings.TrimLeft(code, "0") {
			return true
		}
	}
	return false
}

// category is where a store files a product.
type category struct {
	kind  string   // food, or one of the departments above
	name  string   // the most specific category
	words []string // its words, without the ones in the query
}

func parseCategory(path string, query []string) category {
	levels := strings.Split(strings.Trim(path, "/"), "/")
	if len(levels) == 1 && levels[0] == "" {
		return category{}
	}

	found := category{kind: "alimentos"}
	department := parse(levels[0]).words
	for _, d := range departments {
		for _, word := range d.words {
			if hasWord(department, word, sameWord) {
				found.kind = d.kind
				break
			}
		}
		if found.kind != "alimentos" {
			break
		}
	}

	leaf := parse(levels[len(levels)-1]).words
	found.name = strings.Join(leaf, " ")
	for _, word := range leaf {
		if !hasWord(query, word, sameWord) {
			found.words = append(found.words, base(word))
		}
	}
	return found
}

// startsWith tells if a name starts with a word of the query: "Asado de tira", or "Coca Cola Zero" for "cocacola".
func startsWith(name text, query []string) bool {
	if len(name.words) == 0 {
		return false
	}
	joined := name.words[0]
	if hasWord(query, joined, sameWord) {
		return true
	}
	for i := 1; i < len(name.words) && i < maxJoinedWords; i++ {
		joined += name.words[i]
		if hasWord(query, joined, sameWord) {
			return true
		}
	}
	return false
}

// MarkRelated flags the products that have the words of the query but are something else, so they can be shown
// after the rest: the board for "asado", the cereal for "chocolate amargo". The list has to keep, for each store,
// the order in which the store returned the products, because its first results count more.
//
// What people look for is learnt from the results themselves. Product names start with what the product is, so
// the ones that start with a word of the query ("Asado de tira") tell which categories are the right ones.
func MarkRelated(productsList []Schema, query string) []Schema {
	marked := make([]Schema, len(productsList))
	copy(marked, productsList)

	words := parse(query).words
	if len(words) == 0 || barcode.MatchString(strings.TrimSpace(query)) {
		return marked
	}

	categories := make([]category, len(marked))
	starts := make([]bool, len(marked))
	weights := make([]float64, len(marked))
	seen := map[string]int{}
	var total, startsTotal float64

	for i, product := range marked {
		categories[i] = parseCategory(product.Category, words)
		starts[i] = startsWith(parse(product.Name), words)
		seen[product.Source]++
		weights[i] = 1 / float64(seen[product.Source])
		total += weights[i]
		if starts[i] {
			startsTotal += weights[i]
		}
	}

	isProductName := startsTotal >= total*productNameShare
	kinds := map[string]float64{}
	names := map[string]float64{}
	var kindsTotal float64
	for i := range marked {
		if categories[i].kind == "" {
			continue
		}
		names[categories[i].name] += weights[i]
		if starts[i] || !isProductName {
			kinds[categories[i].kind] += weights[i]
			kindsTotal += weights[i]
		}
	}

	rightKind := func(c category) bool { return kinds[c.kind] >= kindsTotal*relevantShare }

	rightNames := map[string]bool{}
	rightWords := map[string]bool{}
	for i, c := range categories {
		if c.kind == "" || !rightKind(c) {
			continue
		}
		if (starts[i] && isProductName) || names[c.name] >= total*relevantShare {
			rightNames[c.name] = true
			for _, word := range c.words {
				rightWords[word] = true
			}
		}
	}

	for i, c := range categories {
		switch {
		case c.kind == "":
			// The store does not say where it belongs, so only the name can tell.
			marked[i].Related = isProductName && !starts[i]
		case !rightKind(c):
			marked[i].Related = !rightNames[c.name]
		case isProductName && !starts[i]:
			related := !rightNames[c.name]
			for _, word := range c.words {
				if rightWords[word] {
					related = false
				}
			}
			marked[i].Related = related
		}
	}
	return marked
}
