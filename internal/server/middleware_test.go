package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"timterests/cmd/web"
	"timterests/internal/auth"
	"timterests/internal/server"
)

func TestCacheControlMiddlewareSetsAssetLifetime(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		cacheControl string
	}{
		{"image gets the long lifetime", "/assets/images/background.jpg", "public, max-age=604800"},
		{"stylesheet gets the short lifetime", "/assets/css/styles.css", "public, max-age=60"},
		{"script gets the short lifetime", "/assets/js/buttons.js", "public, max-age=60"},
	}

	handler := server.CacheControlMiddleware(http.FileServer(http.FS(web.Files)))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200 for %s, got %d", tt.path, rec.Code)
			}

			if got := rec.Header().Get("Cache-Control"); got != tt.cacheControl {
				t.Errorf("Cache-Control = %q, want %q", got, tt.cacheControl)
			}
		})
	}
}

func TestCacheControlMiddlewareSetsPageLifetime(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		admin        bool
		cacheControl string
	}{
		{"public page is held at the edge only", "/article", false, "public, max-age=0, s-maxage=60"},
		{"page for an admin is never stored", "/article", true, "no-store"},
		{"stylesheet for an admin keeps its lifetime", "/assets/css/styles.css", true, "public, max-age=60"},
		{"unlisted asset for an admin keeps its lifetime", "/assets/site.webmanifest", true, "public, max-age=60"},
		{"image for an admin keeps its lifetime", "/storage/images/a.png", true, "public, max-age=604800"},
		{"health is never stored", "/health", false, "no-store"},
		{"login is never stored", "/login", false, "no-store"},
		{"logout is never stored", "/logout", false, "no-store"},
		{"auth callback is never stored", "/auth/callback", false, "no-store"},
	}

	handler := server.CacheControlMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := auth.WithAuthenticated(t.Context(), tt.admin)
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, tt.path, nil)

			handler.ServeHTTP(rec, req)

			if got := rec.Header().Get("Cache-Control"); got != tt.cacheControl {
				t.Errorf("Cache-Control = %q, want %q", got, tt.cacheControl)
			}
		})
	}
}

func TestOriginSecretMiddleware(t *testing.T) {
	tests := []struct {
		name   string
		secret string
		path   string
		header string
		want   int
	}{
		{"open when no secret is configured", "", "/articles", "", http.StatusOK},
		{"rejects a missing header", "s3cret", "/articles", "", http.StatusForbidden},
		{"rejects a wrong header", "s3cret", "/articles", "wrong", http.StatusForbidden},
		{"accepts the matching header", "s3cret", "/articles", "s3cret", http.StatusOK},
		{"leaves health open for the readiness check", "s3cret", "/health", "", http.StatusOK},
	}

	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := server.OriginSecretMiddleware(tt.secret, ok)
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)

			if tt.header != "" {
				req.Header.Set("X-Origin-Secret", tt.header)
			}

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestMaxBytesMiddlewareRejectsOversizedBody(t *testing.T) {
	s := &server.Server{}

	drainBody := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)

			return
		}

		w.WriteHeader(http.StatusOK)
	})

	handler := s.MaxBytesMiddleware(drainBody)

	oversized := strings.NewReader(strings.Repeat("x", 11*1024*1024))

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", oversized)

	handler.ServeHTTP(rec, req)

	if rec.Code == http.StatusOK {
		t.Error("expected rejection for oversized body, but got 200")
	}
}
