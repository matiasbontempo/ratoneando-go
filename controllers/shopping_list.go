package controllers

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"ratoneando/config"
	"ratoneando/scrapers"
)

var listBarcode = regexp.MustCompile(`^\d{8,14}$`)

// parseBarcodes reads the barcodes of a list, without the repeated ones. It fails with one that is not a barcode.
func parseBarcodes(raw string) ([]string, bool) {
	var barcodes []string
	seen := map[string]bool{}
	for _, code := range strings.Split(raw, ",") {
		if !listBarcode.MatchString(code) {
			return nil, false
		}
		if !seen[code] {
			seen[code] = true
			barcodes = append(barcodes, code)
		}
	}
	return barcodes, true
}

// ShoppingList prices the same products in every store, so the whole list can be compared.
//
//	GET /list?eans=7793704000928,7790742363008[&cp=5000]
func ShoppingList(c *gin.Context) {
	if !isAllowedReferer(c.Request.Referer()) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden."})
		return
	}

	barcodes, ok := parseBarcodes(c.Query("eans"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "eans must be barcodes separated by commas."})
		return
	}
	if len(barcodes) > scrapers.MaxListProducts {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "A list can have up to " + strconv.Itoa(scrapers.MaxListProducts) + " products.",
		})
		return
	}

	postalCode := c.Query("cp")
	if postalCode != "" && !validPostalCode(postalCode) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Postal code must have four digits."})
		return
	}

	result := scrapers.PriceList(barcodes, postalCode)

	if len(result.Failed) > 0 {
		c.Header("Cache-Control", "public, max-age="+strconv.Itoa(config.PARTIAL_CACHE_EXPIRATION))
	} else {
		c.Header("Cache-Control", "public, max-age="+config.RESPONSE_CACHE_EXPIRATION)
	}
	if result.Cached {
		c.Header("X-Cache", "HIT")
	}
	c.JSON(http.StatusOK, gin.H{
		"stores":              result.Stores,
		"failedScrapers":      result.Failed,
		"storesWithoutBranch": result.Without,
		"timestamp":           result.Time,
		"postalCode":          postalCode,
	})
}
