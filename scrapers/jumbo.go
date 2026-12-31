package scrapers

import (
	"encoding/json"
	"fmt"

	"ratoneando/cores/api"
	"ratoneando/products"
	"ratoneando/utils/logger"
)

type ResponseProduct struct {
	ProductId   string   `json:"productId"`
	ProductName string   `json:"productName"`
	Link        string   `json:"link"`
	Categories  []string `json:"categories"`
	ProductData []string `json:"ProductData"`
	Items       []struct {
		Ean    string `json:"ean"`
		Images []struct {
			ImageUrl string `json:"imageUrl"`
		} `json:"images"`
		Sellers []struct {
			CommertialOffer struct {
				Price                float64 `json:"Price"`
				ListPrice            float64 `json:"ListPrice"`
				PriceWithoutDiscount float64 `json:"PriceWithoutDiscount"`
				AvailableQuantity    int     `json:"AvailableQuantity"`
				IsAvailable          bool    `json:"IsAvailable"`
			} `json:"commertialOffer"`
		} `json:"sellers"`
	} `json:"items"`
}

type ProductData struct {
	MeasurementUnitUn string  `json:"MeasurementUnit"`
	UnitMultiplierUn  float64 `json:"UnitMultiplier"`

	// The real key in Jumbo's JSON is "measurement_unit". "kg" marks products sold by weight (meat, cold cuts,
	// cheese): their price is per kilo, whatever weight the name mentions ("100 Grs" is the slice size).
	SoldBy string `json:"measurement_unit"`
}

// storeUnit is the unit Jumbo itself declares for the price. Only weight-sold products have one: for the rest the
// size has to be read from the name.
func storeUnit(data ProductData) string {
	if data.MeasurementUnitUn != "" {
		return data.MeasurementUnitUn
	}
	if data.SoldBy == "kg" {
		return "KG"
	}
	return ""
}

type RawProduct struct {
	ResponseProduct
	ProductData
}

type ResponseStructure []ResponseProduct

func Jumbo(query string) ([]products.Schema, error) {
	return api.Core(api.CoreProps[ResponseStructure, RawProduct]{
		Query:         query,
		BaseUrl:       "https://www.jumbo.com.ar",
		SearchPattern: func(q string) string { return "/api/catalog_system/pub/products/search/?ft=" + q },
		Source:        "jumbo",
		Normalizer: func(response ResponseStructure) []RawProduct {
			var normalizedProducts []RawProduct

			for _, rawProduct := range response {
				var productData ProductData

				if len(rawProduct.ProductData) == 0 {
					continue
				}

				err := json.Unmarshal([]byte(rawProduct.ProductData[0]), &productData)

				if err != nil {
					logger.LogWarn(fmt.Sprintf("Error unmarshalling product data: %s", err))
					continue
				}

				normalizedProducts = append(normalizedProducts, RawProduct{
					ResponseProduct: rawProduct,
					ProductData:     productData,
				})
			}

			return normalizedProducts
		},
		Extractor: func(rawProduct RawProduct) products.ExtendedSchema {
			var category string
			if len(rawProduct.Categories) > 0 {
				category = rawProduct.Categories[0] // the most specific one goes first
			}

			var barcodes []string
			for _, item := range rawProduct.Items {
				barcodes = append(barcodes, item.Ean)
			}

			return products.ExtendedSchema{
				ID:          rawProduct.ProductId,
				Source:      "jumbo",
				Name:        rawProduct.ProductName,
				Link:        rawProduct.Link,
				Image:       rawProduct.Items[0].Images[0].ImageUrl,
				Unavailable: !rawProduct.Items[0].Sellers[0].CommertialOffer.IsAvailable,
				Price:       rawProduct.Items[0].Sellers[0].CommertialOffer.Price,
				ListPrice:   rawProduct.Items[0].Sellers[0].CommertialOffer.ListPrice,
				Unit:        storeUnit(rawProduct.ProductData),
				UnitFactor:  rawProduct.UnitMultiplierUn,
				Category:    category,
				Barcodes:    barcodes,
			}
		},
	})
}
