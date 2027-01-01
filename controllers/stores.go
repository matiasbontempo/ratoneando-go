package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"ratoneando/scrapers"
)

// Stores tells which stores a country compares now, so the web names the ones that are on.
func Stores(c *gin.Context) {
	if !isAllowedReferer(c.Request.Referer()) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden."})
		return
	}
	country, ok := scrapers.CountryFor(c.Query("country"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unknown country."})
		return
	}
	c.Header("Cache-Control", "public, max-age=60")
	c.JSON(http.StatusOK, gin.H{"stores": country.Sources()})
}
