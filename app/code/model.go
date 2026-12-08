package code

import (
	"errors"
	"net/http"

	"github.com/dux/sl-cal/lux"
)

// isNotFound is true for lux's 404, a ref or column value that names no row.
func isNotFound(err error) bool {
	var e *lux.Error
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// orEmpty is list, or an empty list for nil, so an export encodes [] instead of null.
func orEmpty(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}
