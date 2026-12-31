package vtex

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"ratoneando/cores/api"
	"ratoneando/products"
)

const regionalCount = 10

// The price is asked for in the offer of each seller. priceRange, which the search without a
// postal code uses, keeps the default store's price whatever the region.
//
// The query travels as text and not as a persisted hash, so it does not depend on
// VTEX_SHA256_HASH and does not expire with it.
const regionalQuery = `query($q:String,$to:Int,$facets:[SelectedFacetInput]){` +
	`productSearch(fullText:$q,to:$to,hideUnavailableItems:true,selectedFacets:$facets)` +
	`@context(provider:"vtex.search-graphql"){products{productId productName linkText ` +
	`items{measurementUnit images{imageUrl} sellers{sellerId sellerDefault ` +
	`commertialOffer{Price AvailableQuantity}}}}}}`

type RegionalProps struct {
	BaseUrl string
	Source  string
	Query   string
	Region  Region

	// Products the store measures in "kg" are priced per kilo, whatever size their name mentions.
	// True for Jumbo, Disco and Vea; not checked for the other chains.
	PricedPerKilo bool
}

type regionalOffer struct {
	Price             float64
	AvailableQuantity float64
}

type regionalProduct struct {
	ProductId   string
	ProductName string
	LinkText    string
	Items       []struct {
		MeasurementUnit string
		Images          []struct{ ImageUrl string }
		Sellers         []struct {
			SellerId        string
			SellerDefault   bool
			CommertialOffer regionalOffer
		}
	}
}

type regionalResponse struct {
	Data struct {
		ProductSearch struct {
			Products []regionalProduct
		}
	}
}

// encodeRegionalQuery gets the query already path-escaped by api.Core, so it is read back first.
func encodeRegionalQuery(escaped string, region Region) string {
	query, err := url.PathUnescape(escaped)
	if err != nil {
		query = escaped
	}

	facets := []map[string]string{}
	if region.Id != "" {
		facets = append(facets, map[string]string{"key": "region-id", "value": region.Id})
	}
	variables, _ := json.Marshal(map[string]interface{}{"q": query, "to": regionalCount - 1, "facets": facets})

	params := url.Values{
		"workspace": {"master"},
		"maxAge":    {"medium"},
		"appsEtag":  {"remove"},
		"domain":    {"store"},
		"locale":    {"es-AR"},
		"variables": {string(variables)},
		"query":     {regionalQuery},
	}
	return "?" + params.Encode()
}

// offer is the default seller's offer that can be bought, or the first one that can.
func (product regionalProduct) offer() (regionalOffer, bool) {
	if len(product.Items) == 0 {
		return regionalOffer{}, false
	}
	var found *regionalOffer
	for i := range product.Items[0].Sellers {
		seller := &product.Items[0].Sellers[i]
		if seller.CommertialOffer.Price <= 0 || seller.CommertialOffer.AvailableQuantity <= 0 {
			continue
		}
		if seller.SellerDefault {
			return seller.CommertialOffer, true
		}
		if found == nil {
			found = &seller.CommertialOffer
		}
	}
	if found == nil {
		return regionalOffer{}, false
	}
	return *found, true
}

// RegionalCore searches a VTEX store with the prices of a region.
func RegionalCore(props RegionalProps) ([]products.Schema, error) {
	return api.Core(api.CoreProps[regionalResponse, regionalProduct]{
		Query:         props.Query,
		BaseUrl:       props.BaseUrl + "/_v/segment/graphql/v1/",
		SearchPattern: func(escaped string) string { return encodeRegionalQuery(escaped, props.Region) },
		Source:        props.Source,
		Normalizer: func(response regionalResponse) []regionalProduct {
			var sellable []regionalProduct
			for _, product := range response.Data.ProductSearch.Products {
				if _, ok := product.offer(); ok {
					sellable = append(sellable, product)
				}
			}
			return sellable
		},
		Extractor: func(product regionalProduct) products.ExtendedSchema {
			offer, _ := product.offer()
			item := product.Items[0]

			result := products.ExtendedSchema{
				ID:     product.ProductId,
				Name:   product.ProductName,
				Link:   fmt.Sprintf("%s/%s/p", props.BaseUrl, product.LinkText),
				Price:  offer.Price,
				Source: props.Source,
			}
			if len(item.Images) > 0 {
				result.Image = item.Images[0].ImageUrl
			}
			if props.PricedPerKilo && strings.EqualFold(item.MeasurementUnit, "kg") {
				result.Unit = "KG"
			}
			return result
		},
	})
}
