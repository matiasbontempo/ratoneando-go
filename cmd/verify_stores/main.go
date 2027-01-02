// Command verify_stores asks every VTEX store of a country for a product and shows what came back.
//
//	go run ./cmd/verify_stores [-country co] [query]
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"ratoneando/config"
	"ratoneando/products"
	"ratoneando/scrapers"
)

func main() {
	code := flag.String("country", "", "country code, Argentina without it")
	flag.Parse()
	config.EXTRA_STORES = os.Getenv("EXTRA_STORES")

	query := "mayonesa"
	if flag.NArg() > 0 {
		query = strings.ToLower(strings.Join(flag.Args(), " "))
	}

	country, ok := scrapers.CountryFor(*code)
	if !ok {
		fmt.Printf("❌ unknown country %q\n", *code)
		os.Exit(2)
	}

	failed := false
	for _, store := range country.Stores {
		found, err := store.Search(query)
		if err != nil {
			failed = true
			fmt.Printf("❌ %s: no answer\n", store.Source)
			continue
		}
		matches := products.Filter(found, query)
		fmt.Printf("✅ %s: %d products, %d match %q\n", store.Source, len(found), len(matches), query)
		for _, product := range matches {
			fmt.Printf("   %s  $%.2f  ($%.2f x %s)  %s\n", product.ID, product.Price, product.UnitPrice, product.Unit, product.Name)
		}
	}
	if failed {
		os.Exit(1)
	}
}
