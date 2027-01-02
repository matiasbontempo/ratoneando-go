package config

import (
	"slices"
	"testing"
)

func TestSpainAutomaticStoresOnlyInRailwayBeta(t *testing.T) {
	previous := EXTRA_STORES
	t.Cleanup(func() { EXTRA_STORES = previous })
	EXTRA_STORES = "co-olimpica"
	for _, tc := range []struct {
		env, branch, override string
		want                  bool
	}{
		{"beta", "release/beta", "", true},
		{"beta", "release/beta", "false", false},
		{"production", "release/beta", "", false},
		{"beta", "main", "", false},
		{"", "release/beta", "", false},
		{"beta", "", "", false},
	} {
		t.Setenv("RAILWAY_ENVIRONMENT_NAME", tc.env)
		t.Setenv("RAILWAY_GIT_BRANCH", tc.branch)
		t.Setenv("SPAIN_BETA_AUTOSTORES", tc.override)
		stores := ExtraStores()
		if !slices.Contains(stores, "co-olimpica") {
			t.Fatal("lost configured store")
		}
		for _, s := range []string{"es-froiz", "es-gadis", "es-aldi", "es-ametller"} {
			if slices.Contains(stores, s) != tc.want {
				t.Errorf("%v: got %v", tc, stores)
			}
		}
	}
}
