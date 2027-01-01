package vtex

import (
	"fmt"
	"strings"

	"ratoneando/cores/api"
	"ratoneando/products"
)

// MaxListBarcodes is how many products fit in one request. Ten were tried in every store.
const MaxListBarcodes = 10

// resultsPerBarcode leaves room for the packs that share the code of what they have inside.
const resultsPerBarcode = 3

type listResponse struct {
	Data map[string]struct {
		Products []Product
	}
}

// listUrl asks for several barcodes at once, each one as a search of its own: a shopping list costs the store a
// single request.
func listUrl(barcodes []string, region string) string {
	declaration, facets := "", ""
	variables := map[string]any{}
	if region != "" {
		declaration, facets = "($facets:[SelectedFacetInput])", ",selectedFacets:$facets"
		variables["facets"] = []map[string]string{{"key": "region-id", "value": region}}
	}

	var text strings.Builder
	text.WriteString("query" + declaration + "{")
	for _, code := range barcodes {
		fmt.Fprintf(&text, `b%s:productSearch(fullText:"%s",to:%d,hideUnavailableItems:true%s)`+
			`@context(provider:"vtex.search-graphql"){...found}`, code, code, resultsPerBarcode-1, facets)
	}
	text.WriteString("}fragment found on ProductSearch{" + productFields + "}")

	return graphqlUrl(text.String(), variables, "")
}

// List finds products by barcode. The ones the store does not have, or has no stock of, are not in the answer. It
// takes up to MaxListBarcodes, and only digits: they are written in the query.
func List(props CoreProps, barcodes []string) (map[string]products.Schema, error) {
	for _, code := range barcodes {
		if !barcode.MatchString(code) {
			return nil, fmt.Errorf("%q is not a barcode", code)
		}
	}

	type match struct {
		code    string
		product Product
	}
	var matches []match

	list, err := api.Core(api.CoreProps[listResponse, Product]{
		Query:         "list of " + fmt.Sprint(len(barcodes)),
		BaseUrl:       props.BaseUrl,
		SearchPattern: func(string) string { return listUrl(barcodes, props.Region) },
		Source:        props.Source,
		Normalizer: func(response listResponse) []Product {
			matches = nil
			for _, code := range barcodes {
				if product, ok := withBarcode(response.Data["b"+code].Products, code); ok {
					matches = append(matches, match{code, product})
				}
			}
			found := make([]Product, len(matches))
			for i := range matches {
				found[i] = matches[i].product
			}
			return found
		},
		Extractor: func(product Product) products.ExtendedSchema { return extract(props, product) },
	})
	if err != nil {
		return nil, err
	}

	found := map[string]products.Schema{}
	for i, product := range list {
		if product.Name != "" { // the core leaves a blank one in place of what has no stock
			product.Barcode = matches[i].code
			found[matches[i].code] = product
		}
	}
	return found, nil
}

// withBarcode finds the product that has the code, with that item alone: the same product can come in several sizes.
func withBarcode(list []Product, code string) (Product, bool) {
	for _, product := range list {
		for _, item := range product.Items {
			if strings.TrimLeft(item.Ean, "0") == strings.TrimLeft(code, "0") {
				product.Items = []Item{item}
				return product, true
			}
		}
	}
	return Product{}, false
}
