package vtex

import (
	"fmt"

	"ratoneando/cores/api"
	"ratoneando/products"
)

func Core(props CoreProps) ([]products.Schema, error) {
	// The catalog has no regions. As a second attempt it would give the default prices as if they were local, so a
	// regional search asks the same again.
	fallback := CatalogUrl
	if props.Region != "" || props.SearchOnly {
		fallback = nil
	}

	return api.Core(api.CoreProps[Response, Product]{
		Query:           props.Query,
		BaseUrl:         props.BaseUrl,
		SearchPattern:   func(query string) string { return searchUrl(query, props.Region, props.Locale) },
		FallbackPattern: fallback,
		Source:          props.Source,
		Normalizer:      func(response Response) []Product { return response.Products },
		Extractor:       func(product Product) products.ExtendedSchema { return extract(props, product) },
	})
}

func extract(props CoreProps, product Product) products.ExtendedSchema {
	if len(product.Items) == 0 || len(product.Items[0].Images) == 0 {
		return products.ExtendedSchema{Unavailable: true}
	}
	item := product.Items[0]
	seller, available := item.seller()

	var category string
	if len(product.Categories) > 0 {
		category = product.Categories[0]
	}

	var barcodes []string
	for _, item := range product.Items {
		barcodes = append(barcodes, item.Ean)
	}

	found := products.ExtendedSchema{
		ID:          product.ProductId,
		Name:        product.ProductName,
		Link:        fmt.Sprintf("%s/%s/p", props.BaseUrl, product.LinkText),
		Image:       item.Images[0].ImageUrl,
		Unavailable: !available,
		Price:       seller.CommertialOffer.Price,
		ListPrice:   seller.CommertialOffer.ListPrice,
		Unit:        item.unit(),
		Source:      props.Source,
		Category:    category,
		Barcodes:    barcodes,
		CartItem:    item.cartItem(seller, props.Region),
	}
	if props.Adapt != nil {
		props.Adapt(&found)
	}
	return found
}
