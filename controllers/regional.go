package controllers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"ratoneando/products"
	"ratoneando/scrapers"
	"ratoneando/utils/cache"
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

// regionalCacheKey keeps the prices of a place apart from the general ones, which are cached under
// the bare query. The query has no uppercase letters, so the prefix cannot clash with one.
func regionalCacheKey(postalCode, query string) string {
	return "CP:" + postalCode + ":" + query
}

// regionalResponse builds the answer for a postal code. It never touches the price history: that
// one is stored without a region, so another city's price would look like a rise or a drop.
func regionalResponse(postalCode, query string, result scrapers.RegionalResult) gin.H {
	return gin.H{
		"products":            products.Sort(products.Fuzzy(result.Products, query)),
		"failedScrapers":      result.Failed,
		"timestamp":           time.Now(),
		"postalCode":          postalCode,
		"branches":            result.Branches,
		"storesWithoutBranch": result.Without,
	}
}

// regionalSearch answers a search that carries a postal code. The query was already validated.
func regionalSearch(c *gin.Context, query, postalCode string) {
	if !validPostalCode(postalCode) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Postal code must have four digits."})
		return
	}

	key := regionalCacheKey(postalCode, query)
	if cached, _ := cache.Get(key); cached != "" {
		response := gin.H{}
		json.Unmarshal([]byte(cached), &response)

		c.Header("Cache-Control", hitCacheControl(response))
		c.Header("X-Cache", "HIT")
		c.JSON(http.StatusOK, response)
		return
	}

	result := scrapers.SearchRegion(query, postalCode)
	response := regionalResponse(postalCode, query, result)

	stringified, _ := json.Marshal(response)
	cache.Set(key, string(stringified), cacheExpiration(result.Failed))

	c.JSON(http.StatusOK, response)
}
