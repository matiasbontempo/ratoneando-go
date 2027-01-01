package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"ratoneando/scrapers"
)

func TestParseBarcodes(t *testing.T) {
	got, ok := parseBarcodes("7793704000928,7790742363008,7793704000928")
	if !ok || strings.Join(got, ",") != "7793704000928,7790742363008" {
		t.Errorf("unexpected barcodes %v", got)
	}
	for _, bad := range []string{"", ",", "7793704000928,", "yerba", "123", `7793704000928"){`, "779370400092812"} {
		if _, ok := parseBarcodes(bad); ok {
			t.Errorf("%q should not be valid", bad)
		}
	}
}

// None of these gets to a store.
func TestShoppingListRejectsBadRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/list", ShoppingList)

	long := make([]string, scrapers.MaxListProducts+1)
	for i := range long {
		long[i] = "77900000000" + string(rune('0'+i/10)) + string(rune('0'+i%10))
	}
	for _, query := range []string{"", "eans=yerba", "eans=7793704000928&cp=50", "eans=" + strings.Join(long, ",")} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/list?"+query, nil))
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("%q: expected 400, got %d", query, recorder.Code)
		}
	}
}
