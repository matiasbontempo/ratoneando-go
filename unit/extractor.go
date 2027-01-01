package unit

import (
	"strconv"
	"strings"

	"ratoneando/products"

	"github.com/dlclark/regexp2"
)

// A size is a number followed by a unit. Two rules keep it from matching things that merely look like one:
//   - the number cannot start inside another number or word ("285gr" must not become "85g", "N28 Lucchetti"
//     must not become "8 l"). The one exception is a standalone x right before it ("X400ml", "x170g");
//   - the unit cannot be followed by a letter ("7 Up" is not 7 units, "00000 Carrefour" is not 0 cc).
const (
	sizeStart  = `(?:(?<![\p{L}\d.,])|(?<=(?<![\p{L}\d])x))([0-9]+(?:[.,][0-9]{1,3})?) ?`
	sizeUnits  = `litros?|lts?|l|cc|ml|kilos?|kgs?|k|gramos?|grs?|g|c|unidades|unidad|unid|uni|uds?|un|u`
	liquidOnly = `litros?|lts?|l|cc|ml`
	wordEnd    = `(?![\p{L}])`
)

var (
	unitRegex = regexp2.MustCompile(sizeStart+`(`+sizeUnits+`)`+wordEnd, 0)

	// "473 ml x 6 un", "473cc 6un": the size is per unit, so the pack holds count times that size. Only for
	// liquids, where it is unambiguous. For weights the same wording is sometimes the total ("100 g x 50 un").
	sizeTimesCountRegex = regexp2.MustCompile(sizeStart+`(`+liquidOnly+`)`+wordEnd+`\.? ?(?:(?:x|por) ?)?([0-9]{1,2}) ?(?:unidades|unid|uni|un|u)`+wordEnd, 0)

	// "24x285gr", "6 x 473 ml". Group 2 tells both apart: with spaces the number may belong to the name
	// ("Nutrilon 3 x 800 g"), so only the usual pack sizes are trusted.
	countTimesSizeRegex = regexp2.MustCompile(`(?<![\p{L}\d.,°º])([0-9]{1,2})( ?)x ?([0-9]+(?:[.,][0-9]{1,3})?) ?(`+liquidOnly+`|kilos?|kgs?|gramos?|grs?|g)`+wordEnd, 0)

	// "4 Unidades X 330 Ml"
	unitsTimesSizeRegex = regexp2.MustCompile(`(?<![\p{L}\d.,])([0-9]{1,2}) ?(?:unidades|unid|uni|uds?|un|u) ?(?:x|de) ?([0-9]+(?:[.,][0-9]{1,3})?) ?(`+liquidOnly+`)`+wordEnd, 0)

	weightRegex = regexp2.MustCompile(sizeStart+`(kilos?|kgs?|gramos?|grs?|g)`+wordEnd, 0)

	barsRegex = regexp2.MustCompile(`(?<![\p{L}\d.,])(?:x ?([0-9]{1,2})(?![\d.,]| ?(?:kilos?|kgs?|gramos?|grs?|g)(?![\p{L}]))|([0-9]{1,2}) ?(?:unidades|unid|uni|uds?|un|u)(?![\p{L}]))`, 0)

	sachetsRegex = regexp2.MustCompile(`(?<![\p{L}\d.,])([0-9]{1,3}) ?(?:saquitos?|saq|sobres?)`+wordEnd, 0)

	sixPackRegex = regexp2.MustCompile(`(?<![\p{L}])six ?-?pack`+wordEnd, 0)

	// "Tregar125g": last resort, for names where the store forgot the space.
	gluedSizeRegex = regexp2.MustCompile(`(?<=\p{L}{3})([0-9]{2,4}) ?(ml|cc|grs?|g)`+wordEnd, 0)

	metersRegex           = regexp2.MustCompile(`(?<![\d.,])([0-9]{2,3}) ?(?:metros|mts?|m)`+wordEnd, 0)
	rollsRegex            = regexp2.MustCompile(`(?<![\p{L}\d.,])(?:([0-9]{1,2}) ?(?:x|unidades|unid|uni|uds?|un|u|rollos)(?![\p{L}])|x ?([0-9]{1,2})(?![\d.,]| ?(?:metros|mts?|m)(?![\p{L}])))`, 0)
	sheetsTimesRollsRegex = regexp2.MustCompile(`(?<![\d.,])[0-9]{2,3} ?un ?x ?([0-9]{1,2}) ?un`+wordEnd, 0)

	perKiloRegex = regexp2.MustCompile(`(?<![\p{L}])(?:x|por) ?(?:kg|kilos?)`+wordEnd, 0)
)

const maxPackCount = 24

// In kilos: a single bar of soap never weighs more than this, and a pack never weighs so little.
const maxSoapBar = 0.15

var usualPacks = map[int]bool{6: true, 12: true, 18: true, 24: true}

var unitAliases = map[string]string{
	"litro": "l", "litros": "l", "lt": "l", "lts": "l",
	"kilo": "k", "kilos": "k", "kg": "k", "kgs": "k",
	"gramo": "g", "gramos": "g", "gr": "g", "grs": "g",
	"unidad": "un", "unidades": "un", "unid": "un",
	"uds": "ud",
}

func canonicalUnit(unit string) string {
	if alias, ok := unitAliases[unit]; ok {
		return alias
	}
	return unit
}

func ExtractUnit(prod products.ExtendedSchema) (string, float64) {
	if prod.Unit != "" && prod.Unit != "un" {
		return prod.Unit, 1
	}

	title := strings.ToLower(prod.Name)
	if prod.SizeText != "" {
		title = strings.ToLower(prod.SizeText)
	}

	if unit, factor, ok := extractPaper(title); ok {
		return unit, factor
	}
	if unit, factor, ok := extractBundle(title); ok {
		return unit, factor
	}
	if unit, factor, ok := extractSize(title); ok {
		return unit, factor
	}
	if perKilo, err := perKiloRegex.MatchString(title); err == nil && perKilo {
		return kilo, 1
	}
	if unit, factor, ok := matchSize(gluedSizeRegex, title); ok {
		return unit, factor
	}
	if groups := findGroups(sachetsRegex, title); groups != nil {
		if count, err := strconv.Atoi(groups[1]); err == nil && count > 0 {
			return units, float64(count)
		}
	}
	return prod.Unit, 1
}

// extractSize reads the content of a single product, multiplying it when the title says it is a pack.
func extractSize(title string) (string, float64, bool) {
	if groups := findGroups(countTimesSizeRegex, title); groups != nil {
		count := packCount(groups[1])
		glued := groups[2] == ""
		if count > 0 && (glued || usualPacks[count]) {
			if unit, factor, ok := toUnit(groups[3], groups[4]); ok {
				return unit, factor * float64(count), true
			}
		}
	}

	if groups := findGroups(unitsTimesSizeRegex, title); groups != nil {
		if count := packCount(groups[1]); count > 0 {
			if unit, factor, ok := toUnit(groups[2], groups[3]); ok {
				return unit, factor * float64(count), true
			}
		}
	}

	if groups := findGroups(sizeTimesCountRegex, title); groups != nil {
		if count := packCount(groups[3]); count > 0 {
			if unit, factor, ok := toUnit(groups[1], groups[2]); ok {
				return unit, factor * float64(count), true
			}
		}
	}

	if isPerBar(title) {
		if unit, factor, ok := matchSize(weightRegex, title); ok && factor <= maxSoapBar {
			if groups := findGroups(barsRegex, title); groups != nil {
				if count := packCount(groups[1] + groups[2]); count > 0 {
					return unit, factor * float64(count), true
				}
			}
		}
	}

	unit, factor, ok := matchSize(unitRegex, title)
	if ok && unit == liters {
		if isSixPack, err := sixPackRegex.MatchString(title); err == nil && isSixPack {
			return unit, factor * 6, true
		}
	}
	return unit, factor, ok
}

// isPerBar tells if a weight next to a count is the weight of each piece ("90 Grs x 3 Un", "Multipack x3 120 Gr").
// In general it can also be the total, but not for something as small as a bar of soap.
func isPerBar(title string) bool {
	return strings.Contains(title, "jabon") || strings.Contains(title, "jabón") || strings.Contains(title, "multipack")
}

// extractBundle adds up products sold together ("Coca Cola 1,75 Lt & Sprite 1,75 Lt"). It only applies when
// at least two parts carry a size and all of them are weights or all of them are volumes.
func extractBundle(title string) (string, float64, bool) {
	if strings.HasPrefix(title, "combo") {
		title = strings.ReplaceAll(title, " y ", " + ")
	}
	parts := strings.FieldsFunc(title, func(r rune) bool { return r == '&' || r == '+' })
	bundleUnit, total, sized := "", 0.0, 0
	for _, part := range parts {
		unit, factor, ok := extractSize(part)
		if !ok {
			continue
		}
		if (unit != kilo && unit != liters) || (bundleUnit != "" && unit != bundleUnit) {
			return "", 0, false
		}
		bundleUnit = unit
		total += factor
		sized++
	}
	return bundleUnit, total, sized >= 2
}

// extractPaper handles rolls. Toilet paper is compared by meter, because a roll can be 30 or 80 meters long.
// Kitchen rolls are compared by roll: stores mix sheets per roll and sheets per pack, so sheets can't be trusted.
func extractPaper(title string) (string, float64, bool) {
	if strings.Contains(title, "higienico") || strings.Contains(title, "higiénico") {
		length := findGroups(metersRegex, title)
		count := findGroups(rollsRegex, title)
		if length == nil || count == nil {
			return "", 0, false
		}
		size, err := parseNumber(length[1])
		rolls := count[1] + count[2]
		number, countErr := strconv.Atoi(rolls)
		if err != nil || countErr != nil || size <= 0 || number < 1 {
			return "", 0, false
		}
		return meters, size * float64(number), true
	}

	if strings.Contains(title, "rollo") {
		if groups := findGroups(sheetsTimesRollsRegex, title); groups != nil {
			if count, err := strconv.Atoi(groups[1]); err == nil && count > 0 {
				return units, float64(count), true
			}
		}
	}
	return "", 0, false
}

func matchSize(regex *regexp2.Regexp, title string) (string, float64, bool) {
	groups := findGroups(regex, title)
	if groups == nil {
		return "", 0, false
	}
	return toUnit(groups[1], groups[2])
}

func toUnit(value, unit string) (string, float64, bool) {
	size, err := parseNumber(value)
	if err != nil {
		return "", 0, false
	}
	unit = canonicalUnit(unit)
	return unitMapper[strings.ToUpper(unit)], computeUnitFactor(size, unit), true
}

// packCount returns 0 when the number can't be a pack.
func packCount(value string) int {
	count, err := strconv.Atoi(value)
	if err != nil || count < 2 || count > maxPackCount {
		return 0
	}
	return count
}

func findGroups(regex *regexp2.Regexp, title string) []string {
	match, err := regex.FindStringMatch(title)
	if err != nil || match == nil {
		return nil
	}
	groups := []string{}
	for _, group := range match.Groups() {
		groups = append(groups, group.String())
	}
	return groups
}

func parseNumber(value string) (float64, error) {
	return strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64)
}

func computeUnitFactor(content float64, unit string) float64 {
	if unit == "cc" || unit == "c" || unit == "ml" || unit == "g" || unit == "gr" {
		return content / 1000
	}
	return content
}
