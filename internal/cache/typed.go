package cache

import "context"

// Typed is a nil-safe, typed facade over the cache for a single
// (service, region, profile) scope. A nil *DB turns every operation into a
// no-op, so callers never need their own nil checks.
type Typed[T any] struct {
	db      *DB
	service string
	region  string
	profile string
	idFn    func(T) string
	nameFn  func(T) string
	ttl     int
}

// NewTyped creates a typed cache for items of type T. idFn/nameFn derive each
// item's cache ID and display name; ttlSeconds is the freshness window.
func NewTyped[T any](db *DB, service, region, profile string, idFn, nameFn func(T) string, ttlSeconds int) *Typed[T] {
	return &Typed[T]{
		db:      db,
		service: service,
		region:  region,
		profile: profile,
		idFn:    idFn,
		nameFn:  nameFn,
		ttl:     ttlSeconds,
	}
}

// Load returns the cached items and whether any were found (and decoded).
func (c *Typed[T]) Load(ctx context.Context) ([]T, bool) {
	if c.db == nil {
		return nil, false
	}
	res, err := c.db.GetResources(ctx, c.service, c.region, c.profile)
	if err != nil || len(res) == 0 {
		return nil, false
	}
	items, err := Decode[T](res)
	if err != nil {
		return nil, false
	}
	return items, true
}

// Save replaces the cached set for this scope with items.
func (c *Typed[T]) Save(ctx context.Context, items []T) {
	if c.db == nil {
		return
	}
	res, err := Encode(items, c.idFn, c.nameFn)
	if err != nil {
		return
	}
	_ = c.db.ReplaceResources(ctx, c.service, c.region, c.profile, res, c.ttl)
}
