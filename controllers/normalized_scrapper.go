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
	"ratoneando/utils/flight"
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

	// Without a country it is Argentina
	country, ok := scrapers.CountryFor(c.Query("country"))
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unknown country."})
		return
	}

	// With a postal code the prices are the ones of that place. They have their own path, so they
	// never mix with the general cache or with the price history.
	if postalCode := c.Query("cp"); postalCode != "" {
		if !country.PostalCodes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Postal codes are not available in this country."})
			return
		}
		regionalSearch(c, query, postalCode)
		return
	}

	// Cache
	cacheKey := country.CacheKey(query)
	cacheResponse, _ := cache.Get(cacheKey)
	if cacheResponse != "" {
		response := gin.H{}
		json.Unmarshal([]byte(cacheResponse), &response)

		c.Header("Cache-Control", countryCacheControl(country, response))
		c.Header("X-Cache", "HIT")

		c.JSON(http.StatusOK, response)

		return
	}

	// Many people can look for the same thing before it is in the cache. The stores are asked only once.
	c.JSON(http.StatusOK, searches.Do(cacheKey, func() gin.H { return searchStores(country, query, cacheKey) }))
}

var searches flight.Group[gin.H]

// searchStores asks every store of a country, and keeps the answer in the cache.
func searchStores(country scrapers.Country, query, cacheKey string) gin.H {
	var wg sync.WaitGroup
	var mu sync.Mutex

	type result struct {
		Products []products.Schema
		Error    error
	}

	results := make([]result, len(country.Stores))

	for i, store := range country.Stores {
		wg.Add(1)
		go func(i int, store scrapers.Store) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					log.Printf("Recovered from panic in scraper: %v", r)
				}
			}()

			products, err := store.Search(query)
			if err != nil {
				log.Printf("Error executing scraper: %v", err)
			}

			mu.Lock()
			results[i] = result{Products: products, Error: err}
			mu.Unlock()
		}(i, store)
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

	cache.Set(cacheKey, string(stringifiedResponse), cacheExpiration(failedScrappers))

	return response
}
