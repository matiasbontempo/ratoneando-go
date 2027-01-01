package vtex

import (
	"bytes"
	"encoding/json"
	"strings"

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
	// SearchOnly is optional. The second attempt asks for the same again, and not for the catalog.
	SearchOnly bool
}

type Offer struct {
	Price             float64
	ListPrice         float64
	AvailableQuantity float64
}

type Seller struct {
	SellerId        string
	SellerDefault   bool
	CommertialOffer Offer // the typo is VTEX's
}

type Item struct {
	ItemId          string // the SKU, which is what goes in a cart
	Ean             string
	MeasurementUnit string
	UnitMultiplier  float64 // how much is one in a cart: 0.5 when it is sold by the half kilo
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
	seller, ok := i.seller()
	return seller.CommertialOffer, ok
}

func (i Item) seller() (Seller, bool) {
	var found Seller
	for _, seller := range i.Sellers {
		offer := seller.CommertialOffer
		if offer.Price <= 0 || offer.AvailableQuantity <= 0 {
			continue
		}
		if seller.SellerDefault {
			return seller, true
		}
		if found.CommertialOffer.Price == 0 {
			found = seller
		}
	}
	return found, found.CommertialOffer.Price > 0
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

// cartItem is how to put the item in the cart of the store. In a region the search still says that the seller is the
// store itself, with the price of the branch: the cart only has that price if the seller is the branch.
func (i Item) cartItem(seller Seller, region string) products.CartItem {
	found := products.CartItem{Sku: i.ItemId, Seller: seller.SellerId}
	if branch := onlySeller(region); branch != "" {
		found.Seller = branch
	}
	if i.UnitMultiplier != 1 {
		found.Step = i.UnitMultiplier
	}
	if sharedBarcode(i.Ean) && i.MeasurementUnit != "kg" {
		found.Barcode = i.Ean
	}
	return found
}

// sharedBarcode tells the codes of the makers, the same everywhere, from the ones each store prints in its own scales
// and labels. Those start with 2, in the codes of 8, 12 and 13 digits.
func sharedBarcode(ean string) bool {
	if !barcode.MatchString(ean) {
		return false
	}
	digits := strings.TrimLeft(ean, "0")
	own := strings.HasPrefix(digits, "2") && (len(digits) == 8 || len(digits) == 12 || len(digits) == 13)
	return len(digits) >= 8 && !own
}
