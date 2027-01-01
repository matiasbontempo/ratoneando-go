package controllers

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"ratoneando/history"
)

// Inflation returns how much prices changed in Argentina in the last finished month. The web keeps
// the months that were already published, so it only asks here for the ones it doesn't have.
func Inflation(c *gin.Context) {
	if !isAllowedReferer(c.Request.Referer()) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden."})
		return
	}
	month := history.Inflation(time.Now())
	if month == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "There is no new month yet."})
		return
	}
	c.Header("Cache-Control", "public, max-age=3600")
	c.JSON(http.StatusOK, month)
}
