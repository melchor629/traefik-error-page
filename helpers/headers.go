package helpers

import (
	"maps"
	"net/http"
)

// CopyHeaders copies values from the source to the destination headers map.
func CopyHeaders(dest http.Header, src http.Header) {
	maps.Copy(dest, src)
}
