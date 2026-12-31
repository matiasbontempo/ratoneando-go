package controllers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"ratoneando/config"
	"ratoneando/products"
	"ratoneando/scrapers"
)

// validPostalCode accepts the four digits of an Argentine postal code (5000, 1425).
func validPostalCode(postalCode string) bool {
	if len(postalCode) != 4 || postalCode[0] == '0' {
		return false
	}
	for _, digit := range postalCode {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// regionalResponse builds the answer for a postal code, filtered and sorted like the general one.
// It never touches the price history: that one is stored without a region, so another city's price
// would look like a rise or a drop.
func regionalResponse(postalCode, query string, result scrapers.RegionalResult) gin.H {
	filtered := products.Filter(result.Products, query)
	return gin.H{
		"products":            products.Sort(products.MarkRelated(filtered, query)),
		"failedScrapers":      result.Failed,
		"timestamp":           result.Time,
		"postalCode":          postalCode,
		"branches":            result.Branches,
		"storesWithoutBranch": result.Without,
	}
}

// regionalSearch answers a search that carries a postal code. The query was already validated.
// What each chain answers is cached in scrapers, by region.
func regionalSearch(c *gin.Context, query, postalCode string) {
	if !validPostalCode(postalCode) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Postal code must have four digits."})
		return
	}

	result := scrapers.SearchRegion(query, postalCode)

	if len(result.Failed) > 0 {
		c.Header("Cache-Control", "public, max-age="+strconv.Itoa(config.PARTIAL_CACHE_EXPIRATION))
	} else {
		c.Header("Cache-Control", "public, max-age="+config.RESPONSE_CACHE_EXPIRATION)
	}
	if result.Cached {
		c.Header("X-Cache", "HIT")
	}
	c.JSON(http.StatusOK, regionalResponse(postalCode, query, result))
}
