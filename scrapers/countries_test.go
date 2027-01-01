package scrapers

import (
	"slices"
	"testing"

	"ratoneando/config"
)

// The saved answers of a store that was turned off must not be shown, and the ones of Argentina can't get lost.
func TestCacheKeyFollowsTheStores(t *testing.T) {
	t.Cleanup(func() { config.EXTRA_STORES = "" })
	for _, tc := range []struct{ extra, country, key string }{
		{"", "", "V2:arroz"},
		{"co-olimpica", "", "V2:arroz"},
		{"", "co", "COUNTRY:V2:co:co-carulla+co-jumbo+co-megatiendas:arroz"},
		{"co-olimpica", "co", "COUNTRY:V2:co:co-carulla+co-jumbo+co-megatiendas+co-olimpica:arroz"},
		{"co-mercacentro,co-olimpica", "co", "COUNTRY:V2:co:co-carulla+co-jumbo+co-megatiendas+co-olimpica+co-mercacentro:arroz"},
		{"", "cl", "COUNTRY:V2:cl:cl-jumbo+cl-santaisabel:arroz"},
		{"co-olimpica", "uy", "COUNTRY:V2:uy:uy-eldorado+uy-disco+uy-devoto+uy-geant:arroz"},
		{"nothing", "co", "COUNTRY:V2:co:co-carulla+co-jumbo+co-megatiendas:arroz"},
	} {
		config.EXTRA_STORES = tc.extra
		country, _ := CountryFor(tc.country)
		if got := country.CacheKey("arroz"); got != tc.key {
			t.Errorf("%q with %q: %s", tc.country, tc.extra, got)
		}
	}
}

func TestUnknownExtraStores(t *testing.T) {
	t.Cleanup(func() { config.EXTRA_STORES = "" })
	config.EXTRA_STORES = "co-olimpica, co-makro, true"
	if got := UnknownExtraStores(); !slices.Equal(got, []string{"co-makro", "true"}) {
		t.Errorf("got %v", got)
	}
}
