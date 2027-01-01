package vtex

import (
	"bytes"
	"encoding/json"

	"ratoneando/products"
)

type CoreProps struct {
	BaseUrl string
	Source  string
	Query   string
	Region  string // optional: the id of the region whose prices are wanted
	Locale  string // optional: the language of the store, es-AR without it
	// Adapt is optional. It fixes what the stores of another country write in their own way, before the unit price.
	Adapt func(*products.ExtendedSchema)
}

type Offer struct {
	Price             float64
	ListPrice         float64
	AvailableQuantity float64
}

type Seller struct {
	SellerDefault   bool
	CommertialOffer Offer // the typo is VTEX's
}

type Item struct {
	Ean             string
	MeasurementUnit string
	Images          []struct {
		ImageUrl string
	}
	Sellers []Seller
}

type Product struct {
	ProductId   string
	ProductName string
	LinkText    string
	Categories  []string // full paths, the most specific one first
	Items       []Item
}

// Response is the list of products, whichever way the store was asked.
type Response struct {
	Products []Product
}

func (r *Response) UnmarshalJSON(raw []byte) error {
	// The catalog answers with the list itself.
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		return json.Unmarshal(raw, &r.Products)
	}

	var search struct {
		Data struct {
			ProductSearch struct {
				Products []Product
			}
		}
	}
	if err := json.Unmarshal(raw, &search); err != nil {
		return err
	}
	r.Products = search.Data.ProductSearch.Products
	return nil
}

// offer is what the store sells the product for. Marketplace products are also listed, without a price, under the
// store itself.
func (i Item) offer() (Offer, bool) {
	var found Offer
	for _, seller := range i.Sellers {
		offer := seller.CommertialOffer
		if offer.Price <= 0 || offer.AvailableQuantity <= 0 {
			continue
		}
		if seller.SellerDefault {
			return offer, true
		}
		if found.Price == 0 {
			found = offer
		}
	}
	return found, found.Price > 0
}

// unit is the one the price is for. Products sold by weight (meat, cold cuts, cheese, vegetables) have a price per
// kilo, whatever weight the name mentions: that is only the size of the piece. For the rest the size has to be read
// from the name.
func (i Item) unit() string {
	if i.MeasurementUnit == "kg" {
		return "KG"
	}
	return ""
}
