package api

import "ratoneando/products"

type CoreProps[ResponseStructure any, NormalizedProduct any] struct {
	Query         string
	BaseUrl       string
	SearchPattern func(string) string
	// FallbackPattern, when there is one, is another way of asking for the same. The second attempt uses it.
	FallbackPattern func(string) string
	Source          string
	Normalizer      func(ResponseStructure) []NormalizedProduct
	Extractor       func(NormalizedProduct) products.ExtendedSchema
	Raw             bool
}
