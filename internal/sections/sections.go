// Package sections decides which site sections the public can see.
package sections

import (
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"time"

	"timterests/internal/storage"
)

const (
	// Key is where the visibility settings live in the bucket.
	Key = "settings/sections.yaml"

	// Public and Admin are the visibility values. Only Public opens a section to everyone.
	Public = "public"
	Admin  = "admin"

	cacheTTL = 30 * time.Minute
)

// Settings maps a section name to its visibility.
type Settings map[string]string

// Names returns the sections that can be toggled, in nav order.
func Names() []string {
	return []string{"articles", "projects", "reading-list", "about", "letters"}
}

// IsPublic reports whether name is a section set to Public, or not a section at all.
func (s Settings) IsPublic(name string) bool {
	if !slices.Contains(Names(), name) {
		return true
	}

	return s[name] == Public
}

type contextKey struct{}

// WithSettings stores the request's settings so templates can read them.
func WithSettings(ctx context.Context, s Settings) context.Context {
	return context.WithValue(ctx, contextKey{}, s)
}

// FromContext returns the request's settings, or empty settings outside a request.
func FromContext(ctx context.Context) Settings {
	s, ok := ctx.Value(contextKey{}).(Settings)
	if !ok {
		return Settings{}
	}

	return s
}

// Store reads the settings from the bucket and caches them.
type Store struct {
	storage  *storage.Storage
	mu       sync.Mutex
	settings Settings
	loadedAt time.Time
}

// NewStore returns a Store reading from s.
func NewStore(s *storage.Storage) *Store {
	return &Store{storage: s}
}

// Get returns the cached settings, reloading them when stale and keeping the last good copy on error.
func (st *Store) Get(ctx context.Context) Settings {
	st.mu.Lock()
	defer st.mu.Unlock()

	if st.settings != nil && time.Since(st.loadedAt) < cacheTTL {
		return st.settings
	}

	loaded := Settings{}

	err := st.storage.GetPreparedFile(ctx, Key, &loaded)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		log.Printf("sections: failed to load %s: %v", Key, err)

		if st.settings == nil {
			return Settings{}
		}

		return st.settings
	}

	if loaded == nil {
		loaded = Settings{}
	}

	st.settings = loaded
	st.loadedAt = time.Now()

	return loaded
}
