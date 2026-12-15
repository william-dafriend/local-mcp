package pkg

import (
	"time"
)

// modelsCacheTTL is how long CurrentModels reuses a fetched model list.
const modelsCacheTTL = 5 * time.Minute

// modelsCache is the last fetched model list, replaced wholesale on each refresh.
type modelsCache struct {
	models    []Model
	fetchedAt time.Time
}

// meshTimeout bounds every request to the local mesh.
const meshTimeout = 300 * time.Second

// freshCache reports whether cache still holds models fetched within
// modelsCacheTTL of now.
func freshCache(cache modelsCache, now time.Time) bool {
	return cache.models != nil && now.Sub(cache.fetchedAt) < modelsCacheTTL
}

// nextCache returns a new cache holding models as of now, replacing the old
// cache wholesale rather than mutating it.
func nextCache(models []Model, now time.Time) modelsCache {
	return modelsCache{models: models, fetchedAt: now}
}

// WithCache returns a copy of the state carrying cache, leaving the receiver
// untouched.
func (s State) WithCache(cache modelsCache) State {
	s.cache = cache
	return s
}

// withCachedStats returns a new slice of models whose stats are merged with
// the stats the cache last held for each model: freshly fetched values win
// for keys both hold, and cached values fill the gaps. Models absent from
// the cache pass through with their own stats.
func withCachedStats(models, cached []Model) []Model {
	merged := make([]Model, len(models))
	for i, m := range models {
		merged[i] = m.WithStats(statsFor(cached, m.ID))
	}
	return merged
}

// statsFor returns the cached stats for id, or nil when the model is unknown.
func statsFor(cached []Model, id string) map[string]any {
	for _, m := range cached {
		if m.ID == id {
			return m.Stats
		}
	}
	return nil
}
