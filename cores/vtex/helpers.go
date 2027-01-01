package vtex

import (
	"encoding/json"
	"net/url"
	"regexp"
)

// resultsPerStore is how many products are asked to each store.
const resultsPerStore = 10

const defaultLocale = "es-AR"

var barcode = regexp.MustCompile(`^\d{8,14}$`)

// The query is written here instead of using the one the stores have saved: that one is identified by a hash that
// changes every few months. Only the fields we read are asked for, so the answers are small.
//
// With a region the price comes in the offer of the seller: priceRange always has the one of the default region.
const (
	searchQuery = `query($q:String,$to:Int){productSearch(fullText:$q,to:$to,hideUnavailableItems:true)` + searchFields

	regionalSearchQuery = `query($q:String,$to:Int,$facets:[SelectedFacetInput]){` +
		`productSearch(fullText:$q,to:$to,hideUnavailableItems:true,selectedFacets:$facets)` + searchFields

	searchFields = `@context(provider:"vtex.search-graphql"){` + productFields + `}}`

	productFields = `products{productId productName linkText categories ` +
		`items{itemId ean measurementUnit unitMultiplier images{imageUrl} ` +
		`sellers{sellerId sellerDefault commertialOffer{Price ListPrice AvailableQuantity}}}}`
)

// SearchUrl is the search the stores use in their own pages. It gets the query already escaped.
func SearchUrl(escapedQuery string) string {
	return searchUrl(escapedQuery, "", "")
}

// searchUrl is the same search, with the prices of a region when there is one.
func searchUrl(escapedQuery, region, locale string) string {
	query, err := url.PathUnescape(escapedQuery)
	if err != nil {
		query = escapedQuery
	}

	text := searchQuery
	variables := map[string]any{"q": query, "to": resultsPerStore - 1}
	if region != "" {
		text = regionalSearchQuery
		variables["facets"] = []map[string]string{{"key": "region-id", "value": region}}
	}
	return graphqlUrl(text, variables, locale)
}

func graphqlUrl(text string, variables map[string]any, locale string) string {
	encoded, _ := json.Marshal(variables)

	if locale == "" {
		locale = defaultLocale
	}

	params := url.Values{}
	params.Set("workspace", "master")
	params.Set("maxAge", "medium")
	params.Set("appsEtag", "remove")
	params.Set("domain", "store")
	params.Set("locale", locale)
	params.Set("query", text)
	params.Set("variables", string(encoded))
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
