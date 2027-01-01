package main

import (
	"strings"

	"github.com/gin-gonic/gin"

	"ratoneando/config"
	"ratoneando/history"
	"ratoneando/middlewares"
	"ratoneando/routes"
	"ratoneando/scrapers"
	"ratoneando/utils/cache"
	"ratoneando/utils/logger"
)

func main() {
	logger.Init()
	config.Init()
	cache.Init()
	if unknown := scrapers.UnknownExtraStores(); len(unknown) > 0 {
		logger.LogWarn("EXTRA_STORES names stores that don't exist: " + strings.Join(unknown, ", "))
	}
	history.Init()
	if config.INDEX_REPORT && history.Active() != nil {
		go history.LogIndexReport(config.HISTORY_DB_PATH, config.INDEX_BASKET)
	}

	gin.SetMode(config.ENV)

	port := config.PORT

	router := gin.Default()

	middlewares.CORS(router)

	// Register routes
	routes.RegisterRoutes(router)

	if err := serve(router, port); err != nil {
		logger.LogFatal("Could not start server: " + err.Error())
	}
}
