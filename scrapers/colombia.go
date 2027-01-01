package scrapers

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"ratoneando/cores/vtex"
	"ratoneando/products"
)

// The sources start with the country because some chains have the same name in two of them: without it the prices
// of the two Jumbos would end up in the same history.
var colombia = Country{
	Code: "co",
	Stores: []Store{
		// Éxito is out: it answers people but not servers (403), and that is for the store to decide.
		colombian("co-carulla", "https://www.carulla.com"),
		colombian("co-olimpica", "https://www.olimpica.com"),
		colombian("co-jumbo", "https://www.jumbocolombia.com"),
	},
}

func colombian(source, baseUrl string) Store {
	return Store{Source: source, Search: func(query string) ([]products.Schema, error) {
		return vtex.Core(vtex.CoreProps{
			Query:   query,
			BaseUrl: baseUrl,
			Source:  source,
			Locale:  "es-CO",
			Adapt:   adaptColombian,
		})
	}}
}

// adaptColombian leaves a product as the rest of the code expects it. The name people see does not change.
func adaptColombian(product *products.ExtendedSchema) {
	product.SizeText = colombianSize(product.Name)
	product.Category = colombianCategory(product.Category)
}

// colombianCategory drops the first level when it only says that it is a supermarket: the one that tells food from
// cleaning is the next.
func colombianCategory(path string) string {
	for _, root := range []string{"/Mercado/", "/Supermercado/"} {
		if rest, found := strings.CutPrefix(path, root); found && rest != "" {
			return "/" + rest
		}
	}
	return path
}

const (
	coNumber = `(\d+(?:[.,]\d+)?)`
	coSize   = coNumber + ` ?(ml|cc|litros?|lts?|l|kilos?|kgs?|gramos?|grs?|g)\b`
	coLiquid = coNumber + ` ?(ml|cc|litros?|lts?|l)\b`
	coCount  = `\b(?:x ?)?(\d{1,3}) ?(?:un|sobres|sachets)\b`
	coEach   = ` ?c ?[-/] ?u\b`
)

var (
	coSpaces = regexp.MustCompile(`\s+`)

	// "(3000 gr)" at the end is what Carulla sells in total, also for packs: "caja x4und 1l (4000 ml)".
	coTotal = regexp.MustCompile(`\((\d+(?:[.,]\d+)? ?\p{L}+)\)$`)

	// "2.500 G" are two thousand five hundred. In kilos and litres those are decimals.
	coThousands = regexp.MustCompile(`\b(\d{1,3})[.,](\d{3}) ?(g|grs?|ml|cc)\b`)

	coUnits = regexp.MustCompile(`(\d) ?(?:unds?|unidad(?:es)?|unid|rollos?|roll)\b`)

	// "29,6 Mts": rolls are only read in whole metres.
	coMeters = regexp.MustCompile(`\b` + coNumber + ` ?(?:metros|mts?|m)\b`)

	// "x6 un x1000ml", "x25 un x500g c-u"
	coCountTimesLiquid = regexp.MustCompile(coCount + ` ?(?:x|de)? ?` + coLiquid)
	coCountTimesEach   = regexp.MustCompile(coCount + ` ?(?:x|de)? ?` + coSize + coEach)

	// "1L x6 un", "800ml x6"
	coLiquidTimesCount = regexp.MustCompile(coLiquid + ` ?x ?(\d{1,2})(?: ?un)?\b`)
)

// colombianSize rewrites a name so the size in it can be read as an Argentine one, with the packs already added up.
// A weight next to a count is only multiplied when the name says it is of each one: "x10und x55g" are ten capsules
// that weigh 55 grams together.
func colombianSize(name string) string {
	title := strings.TrimSpace(coSpaces.ReplaceAllString(strings.ToLower(name), " "))
	paper := strings.Contains(title, "higiénico") || strings.Contains(title, "higienico")

	total := false
	if found := coTotal.FindStringSubmatch(title); found != nil {
		title, total = found[1], true
	}

	title = coThousands.ReplaceAllString(title, "$1$2 $3")
	title = coUnits.ReplaceAllString(title, "$1 un")

	if paper {
		title = coMeters.ReplaceAllStringFunc(title, func(match string) string {
			return strconv.FormatFloat(math.Round(decimal(coMeters.FindStringSubmatch(match)[1])), 'f', -1, 64) + " m"
		})
		if total && strings.HasSuffix(title, " m") {
			title += " x1"
		}
		return "papel higienico " + title
	}
	if total {
		return title
	}

	title = multiply(title, coCountTimesEach, 1, 2, 3)
	title = multiply(title, coCountTimesLiquid, 1, 2, 3)
	return multiply(title, coLiquidTimesCount, 3, 1, 2)
}

// multiply replaces what a pack says with all it holds. It gets the groups with the count, the size and the unit.
func multiply(title string, pack *regexp.Regexp, count, size, unit int) string {
	return pack.ReplaceAllStringFunc(title, func(match string) string {
		groups := pack.FindStringSubmatch(match)
		total := decimal(groups[count]) * decimal(groups[size])
		return " " + strconv.FormatFloat(math.Round(total*1000)/1000, 'f', -1, 64) + " " + groups[unit]
	})
}

func decimal(number string) float64 {
	value, _ := strconv.ParseFloat(strings.ReplaceAll(number, ",", "."), 64)
	return value
}
