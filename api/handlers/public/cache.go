package public

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/raiyan/weather-station/api/config"
)

// Cache keys. The set is closed (one live key plus one per range), so no
// eviction is needed beyond the TTL.
const cacheKeyCurrent = "current"

func cacheKeyReadings(rng string) string { return "readings:" + rng }

// Cache is a small in-process TTL cache for public responses. Public data only
// changes when a reading lands, so a short TTL absorbs viewer polling without
// hiding new data for long.
type Cache struct {
	mu      sync.Mutex
	ttl     time.Duration
	entries map[string]cacheEntry
}

type cacheEntry struct {
	body      []byte
	etag      string
	expiresAt time.Time
}

// NewCache builds a cache; a non-positive ttl falls back to the default.
func NewCache(ttl time.Duration) *Cache {
	if ttl <= 0 {
		ttl = config.DefaultPublicTTL
	}
	return &Cache{ttl: ttl, entries: make(map[string]cacheEntry)}
}

// Get returns a cached payload that is still inside its TTL.
func (c *Cache) Get(key string, now time.Time) (body []byte, etag string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, found := c.entries[key]
	if !found || now.After(e.expiresAt) {
		return nil, "", false
	}
	return e.body, e.etag, true
}

// Set stores a payload for ttl from now.
func (c *Cache) Set(key string, body []byte, etag string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = cacheEntry{body: body, etag: etag, expiresAt: now.Add(c.ttl)}
}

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
