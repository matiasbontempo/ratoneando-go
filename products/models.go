package products

// PriceHistory is a small summary of how a product's price has moved. It is only present when
// there is enough data to say something.
type PriceHistory struct {
	Points     int     `json:"points"`
	WindowDays int     `json:"windowDays"`
	Typical    float64 `json:"typical"`
	Low        float64 `json:"low"`
	High       float64 `json:"high"`
	ChangePct  float64 `json:"changePct"`
	ChangeDays int     `json:"changeDays"`
}

// CartItem is what it takes to find the same product in another store and to put it in the cart of this one.
type CartItem struct {
	Barcode string `json:"barcode,omitempty"` // empty when the store made it up, as in what is sold by weight
	Sku     string `json:"sku,omitempty"`
	Seller  string `json:"seller,omitempty"`
	// Step is how much one unit in the cart is, when it is not one: 0.5 for what goes by the half kilo.
	Step float64 `json:"step,omitempty"`
}

type Schema struct {
	ID        string  `json:"id"`
	Source    string  `json:"source,omitempty"`
	Name      string  `json:"name,omitempty"`
	Link      string  `json:"link,omitempty"`
	Image     string  `json:"image,omitempty"`
	Price     float64 `json:"price,omitempty"`
	Unit      string  `json:"unit,omitempty"`
	UnitPrice float64 `json:"unitPrice,omitempty"`

	// Related marks a product that mentions the query but is something else. It goes after the rest.
	Related bool `json:"related,omitempty"`

	History *PriceHistory `json:"history,omitempty"`

	CartItem

	// Internal fields, used to record price history. They are not part of the public response.
	ListPrice  float64 `json:"-"`
	UnitFactor float64 `json:"-"`

	// Internal fields, used to decide what is relevant. Category is the full path, as the store writes it.
	Category string   `json:"-"`
	Barcodes []string `json:"-"`
}

type ExtendedSchema struct {
	ID          string  `json:"id"`
	Source      string  `json:"source,omitempty"`
	Name        string  `json:"name,omitempty"`
	Link        string  `json:"link,omitempty"`
	Image       string  `json:"image,omitempty"`
	Unavailable bool    `json:"unavailable,omitempty"`
	Price       float64 `json:"price,omitempty"`
	ListPrice   float64 `json:"listPrice,omitempty"`
	Unit        string  `json:"unit,omitempty"`
	UnitPrice   float64 `json:"unitPrice,omitempty"`
	UnitFactor  float64 `json:"unitFactor,omitempty"`

	// SizeText is read instead of the name to find the size, for stores that write it in another way.
	SizeText string `json:"-"`

	Category string   `json:"category,omitempty"`
	Barcodes []string `json:"barcodes,omitempty"`

	CartItem
}
