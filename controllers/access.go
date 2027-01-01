package controllers

import (
	"strings"

	"ratoneando/config"
)

// isAllowedReferer lets requests through in development, and in release only when they come
// from the web app, in any of its addresses.
func isAllowedReferer(referer string) bool {
	if config.ENV != "release" {
		return true
	}
	for _, url := range config.WebUrls() {
		if strings.Contains(referer, url) {
			return true
		}
	}
	return false
}
