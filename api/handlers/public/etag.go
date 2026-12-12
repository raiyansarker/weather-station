package public

import (
	"strconv"
	"strings"
	"time"
)

// etagFor derives a weak validator from the endpoint, the range and the newest
// reading time involved. New data means a new ETag, so a revalidating client is
// told 304 only while nothing has landed.
func etagFor(kind, rng string, newest *time.Time) string {
	parts := make([]string, 0, 3)
	parts = append(parts, kind)
	if rng != "" {
		parts = append(parts, rng)
	}
	if newest == nil {
		parts = append(parts, "empty")
	} else {
		parts = append(parts, strconv.FormatInt(newest.UTC().UnixNano(), 10))
	}
	return `W/"` + strings.Join(parts, "-") + `"`
}

// IfNoneMatchMatches reports whether an If-None-Match header matches etag,
// using the weak comparison RFC 9110 requires for conditional GET.
func IfNoneMatchMatches(header, etag string) bool {
	header = strings.TrimSpace(header)
	if header == "" {
		return false
	}
	if header == "*" {
		return true
	}
	want := strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	for _, candidate := range strings.Split(header, ",") {
		if strings.TrimPrefix(strings.TrimSpace(candidate), "W/") == want {
			return true
		}
	}
	return false
}
