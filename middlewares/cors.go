package middlewares

import (
	"os"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"

	"ratoneando/config"
)

func CORS(router *gin.Engine) {
	corsConfig := cors.Config{
		AllowOrigins: []string{"*"},
	}
	if os.Getenv("NODE_ENV") == "production" {
		corsConfig.AllowOrigins = config.WebUrls()
	}
	router.Use(cors.New(corsConfig))
}
