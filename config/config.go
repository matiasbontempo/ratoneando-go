package config

import (
	"os"
	"ratoneando/utils/logger"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

var (
	PORT                      = "3000"
	ENV                       = "development"
	WEB_URL                   = "http://localhost:5173"
	REDIS_URL                 = "redis://localhost:6379"
	REDIS_CACHE_EXPIRATION    = 28800
	RESPONSE_CACHE_EXPIRATION = "3600"
	EXTRA_STORES              = ""
	CORE_CACHE_EXPIRATION     = 0
	PARTIAL_CACHE_EXPIRATION  = 60
	HISTORY_ENABLED           = false
	HISTORY_PURGE_SOURCES     = ""
	HISTORY_PURGE_BEFORE      = ""
	HISTORY_DB_PATH           = "./data/history.db"
	HISTORY_WINDOW_DAYS       = 60
	HISTORY_MIN_POINTS        = 5
	HISTORY_MIN_SPAN_DAYS     = 14
)

// WebUrls are the addresses the web app is served from: WEB_URL can hold several, separated by commas. The ones of
// ratoneando.org, where the other countries are, are the same in every environment.
func WebUrls() []string {
	urls := []string{"https://ratoneando.org", "https://www.ratoneando.org"}
	return append(urls, splitList(WEB_URL)...)
}

// ExtraStores are the sources of the optional stores that are on: EXTRA_STORES can hold several, separated by commas.
func ExtraStores() []string {
	stores := splitList(EXTRA_STORES)
	// Railway's release/beta deployment may try Spain without editing shared
	// dashboard variables. Both checks are required; production and local
	// environments stay opt-in. An operator can disable the beta defaults and
	// select individual stores using EXTRA_STORES as usual.
	if os.Getenv("RAILWAY_ENVIRONMENT_NAME") == "beta" &&
		os.Getenv("RAILWAY_GIT_BRANCH") == "release/beta" &&
		os.Getenv("SPAIN_BETA_AUTOSTORES") != "false" {
		stores = append(stores, "es-froiz", "es-gadis", "es-aldi", "es-ametller")
	}
	return stores
}

func splitList(value string) []string {
	var items []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

func getEnv(key, defaultValue string) string {
	value, exists := os.LookupEnv(key)
	if !exists {
		return defaultValue
	}
	return value
}

func Init() {
	err := godotenv.Load()
	if err != nil {
		logger.LogWarn("Error loading .env file")
	}

	PORT = getEnv("PORT", "3000")
	ENV = getEnv("ENV", "development")
	WEB_URL = getEnv("WEB_URL", "http://localhost:5173")
	REDIS_URL = getEnv("REDIS_URL", "redis://localhost:6379")
	REDIS_CACHE_EXPIRATION, _ = strconv.Atoi(getEnv("REDIS_CACHE_EXPIRATION", "28800"))
	RESPONSE_CACHE_EXPIRATION = getEnv("RESPONSE_CACHE_EXPIRATION", "3600")
	CORE_CACHE_EXPIRATION, _ = strconv.Atoi(getEnv("CORE_CACHE_EXPIRATION", "0"))
	PARTIAL_CACHE_EXPIRATION, _ = strconv.Atoi(getEnv("PARTIAL_CACHE_EXPIRATION", "60"))
	EXTRA_STORES = getEnv("EXTRA_STORES", "")
	HISTORY_PURGE_SOURCES = getEnv("HISTORY_PURGE_SOURCES", "")
	HISTORY_PURGE_BEFORE = getEnv("HISTORY_PURGE_BEFORE", "")
	HISTORY_ENABLED = getEnv("HISTORY_ENABLED", "false") == "true"
	HISTORY_DB_PATH = getEnv("HISTORY_DB_PATH", "./data/history.db")
	HISTORY_WINDOW_DAYS, _ = strconv.Atoi(getEnv("HISTORY_WINDOW_DAYS", "60"))
	HISTORY_MIN_POINTS, _ = strconv.Atoi(getEnv("HISTORY_MIN_POINTS", "5"))
	HISTORY_MIN_SPAN_DAYS, _ = strconv.Atoi(getEnv("HISTORY_MIN_SPAN_DAYS", "14"))
}
