package scrapers

import "ratoneando/cores/vtex"

// Jumbo, Disco and Vea have regional prices, but their sites do not say which branch serves a
// postal code: they list every branch for any of them. So the branch comes from these tables, by
// the first digits of the postal code. The longest match wins.
//
// The entries marked "checked" were compared with real prices on 2026-12-31. In the others the
// place comes from the name of the branch, and their prices were not looked at.

type branch struct {
	prefix string
	name   string
	seller string // empty: the store's default prices, which are the ones of Buenos Aires city
}

var jumboBranches = []branch{
	{"10", "Capital Federal", "jumboargentinaj5206palermo"}, // checked
	{"11", "Capital Federal", "jumboargentinaj5206palermo"},
	{"12", "Capital Federal", "jumboargentinaj5206palermo"},
	{"13", "Capital Federal", "jumboargentinaj5206palermo"},
	{"14", "Capital Federal", "jumboargentinaj5206palermo"},
	{"160", "Martínez", "jumboargentinaj5202martinez"},
	{"163", "Martínez", "jumboargentinaj5202martinez"},
	{"164", "Martínez", "jumboargentinaj5202martinez"},
	{"1625", "Escobar", "jumboargentinaj5214escobar"},
	{"1629", "Pilar", "jumboargentinaj5211pilar"},
	{"165", "San Martín", "jumboargentinaj5205sanmartin"},
	{"170", "Morón", "jumboargentinaj5208moron"},
	{"171", "Morón", "jumboargentinaj5208moron"},
	{"182", "Lomas de Zamora", "jumboargentinaj5204lomas"},
	{"183", "Lomas de Zamora", "jumboargentinaj5204lomas"},
	{"187", "Quilmes", "jumboargentinaj5207quilmes"},
	{"200", "Rosario", "jumboargentinaj5218rosario"}, // checked
	{"400", "Tucumán", "jumboargentinaj5227tucuman"}, // checked
	{"440", "Salta", "jumboargentinaj5251salta"},
	{"500", "Córdoba", "jumboargentinaj451nuevocentro"}, // checked
	{"501", "Córdoba", "jumboargentinaj451nuevocentro"},
	{"550", "Mendoza", "jumboargentinaj5222mendoza"}, // checked
	{"830", "Neuquén", "jumboargentinaj5216neuquen"}, // checked
	{"900", "Comodoro Rivadavia", "jumboargentinaj5277comodoro"},
}

// Disco also has branches in Greater Buenos Aires, Pinamar, Villa Gesell and Venado Tuerto. Their
// sellers are only numbers and could not be matched to a place yet.
var discoBranches = []branch{
	{"10", "Capital Federal", "jumboargentinad035"}, // checked
	{"11", "Capital Federal", "jumboargentinad035"},
	{"12", "Capital Federal", "jumboargentinad035"},
	{"13", "Capital Federal", "jumboargentinad035"},
	{"14", "Capital Federal", "jumboargentinad035"},
	{"190", "La Plata", "jumboargentinad042"},      // checked
	{"760", "Mar del Plata", "jumboargentinad055"}, // checked
	{"7111", "San Bernardo", "jumboargentinad248"},
	{"500", "Córdoba", "jumboargentinad028"}, // checked
	{"501", "Córdoba", "jumboargentinad028"},
	{"5152", "Villa Carlos Paz", "jumboargentinad448"},
	{"5220", "Jesús María", "jumboargentinad456"},
}

var veaBranches = []branch{
	{"10", "Capital Federal", ""}, // checked
	{"11", "Capital Federal", ""},
	{"12", "Capital Federal", ""},
	{"13", "Capital Federal", ""},
	{"14", "Capital Federal", ""},
	{"190", "La Plata", "jumboargentinav036laplata2"}, // checked
	{"3100", "Paraná", "jumboargentinav943parana"},
	{"3500", "Resistencia", "jumboargentinav674resistencia"},
	{"400", "San Miguel de Tucumán", "jumboargentinav125sarmientotucuman"}, // checked
	{"4200", "Santiago del Estero", "jumboargentinav013santiagodelestero"},
	{"4600", "San Salvador de Jujuy", "jumboargentinav645ciudaddenieva"},
	{"4700", "Catamarca", "jumboargentinav243catamarca"},
	{"500", "Córdoba", "jumboargentinav700cordoba700"}, // checked
	{"501", "Córdoba", "jumboargentinav700cordoba700"},
	{"5300", "La Rioja", "jumboargentinav708larioja"},
	{"540", "San Juan", "jumboargentinav696sanjuan"},
	{"550", "Mendoza", "jumboargentinav546bdalvian"}, // checked
	{"5700", "San Luis", "jumboargentinav860sanluis"},
	{"7000", "Tandil", "jumboargentinav711tandil"},
	{"7630", "Necochea", "jumboargentinav051necochea"},
	{"8000", "Bahía Blanca", "jumboargentinav122bahiablanca"},
	{"8324", "Cipolletti", "jumboargentinav433cipolletti"},
	{"8332", "General Roca", "jumboargentinav910roca"},
	{"9100", "Trelew", "jumboargentinav752trelew"},
	{"9120", "Puerto Madryn", "jumboargentinav706ptomadryn"},
}

// Branches these two chains return for every postal code, even where they have none.
// Seen in CABA, Córdoba, Salta and Ushuaia.
var (
	carrefourShared = []string{
		"carrefourar0042", "carrefourar0137", "carrefourar0144", "carrefourar0167", "carrefourar0191",
		"carrefourar0211", "carrefourar0216", "carrefourar0218", "carrefourar0258", "carrefourar0899",
	}
	masonlineShared = []string{
		"masonlineprod0008", "masonlineprod0014", "masonlineprod0095", "masonlineprod0097",
		"masonlineprod0099", "masonlineprod010", "masonlineprod0101",
	}
)

// branchFor finds the branch of a postal code, or nil when the table has none.
func branchFor(branches []branch, postalCode string) *vtex.Region {
	var best *branch
	for i, candidate := range branches {
		if len(postalCode) < len(candidate.prefix) || postalCode[:len(candidate.prefix)] != candidate.prefix {
			continue
		}
		if best == nil || len(candidate.prefix) > len(best.prefix) {
			best = &branches[i]
		}
	}
	if best == nil {
		return nil
	}
	if best.seller == "" {
		return &vtex.Region{Name: best.name}
	}
	region := vtex.RegionOf(best.name, best.seller)
	return &region
}
