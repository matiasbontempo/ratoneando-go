package controllers

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	"ratoneando/config"
)

func TestInflationEndpoint(t *testing.T) {
	router := gin.New()
	router.GET("/inflation", Inflation)

	config.ENV = "release"
	t.Cleanup(func() { config.ENV = "debug" })
	if code := get(router, "/inflation", "https://example.com/").Code; code != http.StatusForbidden {
		t.Errorf("expected 403 from another site, got %d", code)
	}
	if code := get(router, "/inflation", "https://ratoneando.org/").Code; code != http.StatusNotFound {
		t.Errorf("expected 404 without a month to show, got %d", code)
	}
}
