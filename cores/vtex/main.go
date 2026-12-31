package vtex

import (
	"fmt"

	"ratoneando/cores/api"
	"ratoneando/products"
)

func Core(props CoreProps) ([]products.Schema, error) {
	return api.Core(api.CoreProps[ResponseStructure, RawProduct]{
		Query:         props.Query,
		BaseUrl:       props.BaseUrl + "/_v/segment/graphql/v1/",
		SearchPattern: EncodeQuery,
		Source:        props.Source,
		Normalizer: func(response ResponseStructure) []RawProduct {
			products := response.Data.ProductSuggestions.Products
			expandedProducts := make([]RawProduct, len(products))

			for i, product := range products {
				properties := make(map[PropertyName]string)
				for _, property := range product.Properties {
					properties[property.Name] = property.Values[0]
				}

				expandedProducts[i] = RawProduct{
					ResponseProduct: product,
					Properties:      properties,
				}
			}

			return expandedProducts
		},
		Extractor: func(normalizedProduct RawProduct) products.ExtendedSchema {
			// Add bounds checking before accessing array
			if len(normalizedProduct.Items) == 0 {
				return products.ExtendedSchema{}
			}
			if len(normalizedProduct.Items[0].Images) == 0 {
				return products.ExtendedSchema{}
			}

			var category string
			if len(normalizedProduct.Categories) > 0 {
				category = normalizedProduct.Categories[0] // the most specific one goes first
			}

			var barcodes []string
			for _, item := range normalizedProduct.Items {
				barcodes = append(barcodes, item.Ean)
			}

			return products.ExtendedSchema{
				ID:        normalizedProduct.ProductId,
				Name:      normalizedProduct.ProductName,
				Link:      fmt.Sprintf("%s/%s/p", props.BaseUrl, normalizedProduct.LinkText),
				Image:     normalizedProduct.Items[0].Images[0].ImageUrl,
				Price:     normalizedProduct.PriceRange.SellingPrice.LowPrice,
				ListPrice: normalizedProduct.PriceRange.ListPrice.LowPrice,
				Source:    props.Source,
				Category:  category,
				Barcodes:  barcodes,
			}
		},
	})
}
