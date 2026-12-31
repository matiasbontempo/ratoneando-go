// Command verify_stores asks every VTEX store for a product and shows what came back.
//
//	go run ./cmd/verify_stores [query]
package main

import (
	"fmt"
	"os"
	"strings"

	"ratoneando/products"
	"ratoneando/scrapers"
)

func main() {
	query := "mayonesa"
	if len(os.Args) > 1 {
		query = strings.ToLower(strings.Join(os.Args[1:], " "))
	}

	stores := []struct {
		name   string
		search func(string) ([]products.Schema, error)
	}{
		{"carrefour", scrapers.Carrefour},
		{"diaonline", scrapers.DiaOnline},
		{"disco", scrapers.Disco},
		{"jumbo", scrapers.Jumbo},
		{"masonline", scrapers.MasOnline},
		{"vea", scrapers.Vea},
	}

	failed := false
	for _, store := range stores {
		found, err := store.search(query)
		if err != nil {
			failed = true
			fmt.Printf("❌ %s: no answer\n", store.name)
			continue
		}
		matches := products.Filter(found, query)
		fmt.Printf("✅ %s: %d products, %d match %q\n", store.name, len(found), len(matches), query)
		for _, product := range matches {
			fmt.Printf("   %s  $%.2f  ($%.2f x %s)  %s\n", product.ID, product.Price, product.UnitPrice, product.Unit, product.Name)
		}
	}
	if failed {
		os.Exit(1)
	}
}
