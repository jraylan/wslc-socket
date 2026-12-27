package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// nameQueryKeys are the query parameters that reach wslc as bare arguments.
// The others are passed as the value of an option, which wslc never mistakes
// for an option of its own.
var nameQueryKeys = []string{"name", "names", "fromImage", "repo", "term"}

// rejectOptionNames answers 400 if any name would be read by wslc as an
// option, such as "--output=C:\file". No valid Docker name starts with a dash,
// and wslc has no "--" separator to protect them with.
func rejectOptionNames(c *gin.Context, names ...string) (rejected bool) {
	for _, name := range names {
		if strings.HasPrefix(name, "-") {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{
				"message": fmt.Sprintf("invalid name %q: must not start with a dash", name),
			})
			return true
		}
	}
	return false
}

// checkRequestNames covers the names in the URL for every route. Handlers that
// take one from the request body check it with rejectOptionNames.
func checkRequestNames(c *gin.Context) {
	if rel, ok := stripAPIVersion(c.Request.URL.Path); ok {
		// rel is /<kind>/<name>[/...], and an image name may hold slashes.
		_, name, _ := strings.Cut(strings.TrimLeft(rel, "/"), "/")
		if rejectOptionNames(c, strings.TrimLeft(name, "/")) {
			return
		}
	}
	query := c.Request.URL.Query()
	for _, key := range nameQueryKeys {
		if rejectOptionNames(c, query[key]...) {
			return
		}
	}
}
