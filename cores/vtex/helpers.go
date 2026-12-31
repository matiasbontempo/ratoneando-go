package vtex

import (
	"encoding/json"
	"net/url"
	"regexp"
)

// resultsPerStore is how many products are asked to each store.
const resultsPerStore = 10

var barcode = regexp.MustCompile(`^\d{8,14}$`)

// searchQuery is written here instead of using the one the stores have saved: that one is identified by a hash that
// changes every few months. Only the fields we read are asked for, so the answers are small.
//
// A region goes in as a selectedFacets argument (key "region-id"), and its price comes in the offer of the seller:
// priceRange always has the one of the default region.
const searchQuery = `query($q:String,$to:Int){productSearch(fullText:$q,to:$to,hideUnavailableItems:true)` +
	`@context(provider:"vtex.search-graphql"){products{productId productName linkText categories ` +
	`items{ean measurementUnit images{imageUrl} ` +
	`sellers{sellerDefault commertialOffer{Price ListPrice AvailableQuantity}}}}}}`

// SearchUrl is the search the stores use in their own pages. It gets the query already escaped.
func SearchUrl(escapedQuery string) string {
	query, err := url.PathUnescape(escapedQuery)
	if err != nil {
		query = escapedQuery
	}
	variables, _ := json.Marshal(map[string]any{"q": query, "to": resultsPerStore - 1})

	params := url.Values{}
	params.Set("workspace", "master")
	params.Set("maxAge", "medium")
	params.Set("appsEtag", "remove")
	params.Set("domain", "store")
	params.Set("locale", "es-AR")
	params.Set("query", searchQuery)
	params.Set("variables", string(variables))
	return "/_v/segment/graphql/v1/?" + params.Encode()
}

// CatalogUrl is the public catalog of the store. It has the same products, with the same ids, but its answers are
// about ten times bigger. It is only used when the search fails.
func CatalogUrl(escapedQuery string) string {
	filter := "ft=" + escapedQuery
	if barcode.MatchString(escapedQuery) {
		filter = "fq=alternateIds_Ean:" + escapedQuery
	}
	return "/api/catalog_system/pub/products/search/?_from=0&_to=9&" + filter
}
