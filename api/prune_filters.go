package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
)

// checkPruneFilters rejects prune requests whose filters would silently match
// everything. Prune deletes data, so a filter that can't narrow the selection
// is an error rather than "no filter".
func checkPruneFilters(c *gin.Context) {
	if err := validatePruneFilters(c.Query("filters")); err != nil {
		c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"message": err.Error()})
	}
}

// validatePruneFilters accepts both shapes of the `filters` parameter:
// {"key":{"value":true}} and the older {"key":["value"]}. It refuses values
// switched off with false, blank values, and label filters without any value.
// Which keys each endpoint supports is up to the handler.
func validatePruneFilters(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var byKey map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &byKey); err != nil {
		return fmt.Errorf("invalid filters: %w", err)
	}
	for key, rawValues := range byKey {
		var values []string
		var set map[string]bool
		if err := json.Unmarshal(rawValues, &set); err == nil {
			for v, on := range set {
				if !on {
					return fmt.Errorf("invalid filter '%s': value %q is disabled", key, v)
				}
				values = append(values, v)
			}
		} else if err := json.Unmarshal(rawValues, &values); err != nil {
			return fmt.Errorf("invalid filters: %q is neither an object nor a list", key)
		}
		if slices.ContainsFunc(values, func(v string) bool { return strings.TrimSpace(v) == "" }) {
			return fmt.Errorf("invalid filter '%s': empty value", key)
		}
		if len(values) == 0 && (key == "label" || key == "label!") {
			return fmt.Errorf("invalid filter '%s': no value given", key)
		}
	}
	return nil
}
