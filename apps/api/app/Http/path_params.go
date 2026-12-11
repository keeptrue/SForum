package http

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// DecodePathSegment decodes one route parameter without changing global routing
// behavior. Fiber keeps percent-encoded path parameters by default, so identity
// lookups must decode exactly once. Encoded separators and control characters
// remain invalid instead of becoming path structure or ambiguous identifiers.
func DecodePathSegment(value string) (string, error) {
	decoded, err := url.PathUnescape(value)
	if err != nil {
		return "", fmt.Errorf("decode path segment: %w", err)
	}
	if strings.ContainsAny(decoded, "/\\?#") {
		return "", fmt.Errorf("decoded path segment contains a separator")
	}
	for _, r := range decoded {
		if unicode.IsControl(r) {
			return "", fmt.Errorf("decoded path segment contains a control character")
		}
	}
	return decoded, nil
}
