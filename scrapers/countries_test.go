package scrapers

import (
	"slices"
	"testing"

	"ratoneando/config"
)

// The saved answers of a store that was turned off must not be shown, and the ones from before can't get lost.
func TestCacheKeyFollowsTheExtraStores(t *testing.T) {
	t.Cleanup(func() { config.EXTRA_STORES = "" })
	for _, tc := range []struct{ extra, country, key string }{
		{"", "", "V2:arroz"},
		{"co-olimpica", "", "V2:arroz"},
		{"", "co", "COUNTRY:co:arroz"},
		{"co-olimpica", "co", "COUNTRY:co+co-olimpica:arroz"},
		{"co-mercacentro,co-olimpica", "co", "COUNTRY:co+co-olimpica+co-mercacentro:arroz"},
		{"nothing", "co", "COUNTRY:co:arroz"},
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
