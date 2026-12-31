package controllers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"ratoneando/history"
	"ratoneando/products"
	"ratoneando/scrapers"
	"ratoneando/utils/cache"
)

func NormalizedScraper(c *gin.Context) {
	referer := c.Request.Referer()
	query := c.Query("q")

	// Get the client IP
	clientIp := c.Request.Header.Get("X-Envoy-External-Address")
	if clientIp == "" {
		clientIp = c.ClientIP()
	}

	// Check if the request is coming from a valid source
	if !isAllowedReferer(referer) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Forbidden."})
		return
	}

	// Check if the query is empty
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Query is empty."})
		return
	}

	// Quick check to see if the query is valid
	if strings.ToLower(query) != query {
		fmt.Println("Uppercase query", query, c.Request.Header, clientIp)
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Forbidden",
		})
		return
	}

	// With a postal code the prices are the ones of that place. They have their own path, so they
	// never mix with the general cache or with the price history.
	if postalCode := c.Query("cp"); postalCode != "" {
		regionalSearch(c, query, postalCode)
		return
	}

	// Cache
	cacheResponse, _ := cache.Get(query)
	if cacheResponse != "" {
		response := gin.H{}
		json.Unmarshal([]byte(cacheResponse), &response)

		c.Header("Cache-Control", hitCacheControl(response))
		c.Header("X-Cache", "HIT")

		c.JSON(http.StatusOK, response)

		return
	}

	// Middlewares
	// TODO

	// Run the scrapers
	var wg sync.WaitGroup
	var mu sync.Mutex

	scrappers := []func(string) ([]products.Schema, error){
		scrapers.Carrefour,
		// scrapers.Coto,
		scrapers.DiaOnline,
		scrapers.Disco,
		// scrapers.Farmacity, // disabled: a pharmacy, not part of the supermarket comparison
		scrapers.Jumbo,
		scrapers.MasOnline,
		// scrapers.MercadoLibre, // disabled: a marketplace, prices are not comparable
		scrapers.Vea,
	}

	type result struct {
		Products []products.Schema
		Error    error
	}

	results := make([]result, len(scrappers))

	for i, scrapper := range scrappers {
		wg.Add(1)
		go func(i int, scrapper func(string) ([]products.Schema, error)) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("Recovered from panic in scraper: %v", r)
				}
			}()

			products, err := scrapper(query)
			if err != nil {
				log.Printf("Error executing scraper: %v", err)
			}

			mu.Lock()
			results[i] = result{Products: products, Error: err}
			mu.Unlock()
		}(i, scrapper)
	}

	wg.Wait()

	var failedScrappers []string
	var normalizedProducts []products.Schema

	for _, result := range results {
		if result.Error != nil {
			failedScrappers = append(failedScrappers, result.Error.Error())
		} else {
			normalizedProducts = append(normalizedProducts, result.Products...)
		}
	}

	filteredProducts := products.Filter(normalizedProducts, query)
	history.Record(filteredProducts)
	sortedProducts := products.Sort(products.MarkRelated(filteredProducts, query))
	history.Annotate(sortedProducts)

	response := gin.H{
		"products":       sortedProducts,
		"failedScrapers": failedScrappers,
		"timestamp":      time.Now(),
	}
	// Cache the response
	stringifiedResponse, _ := json.Marshal(response)

	cache.Set(query, string(stringifiedResponse), cacheExpiration(failedScrappers))

	// Return the products
	c.JSON(http.StatusOK, response)
}
