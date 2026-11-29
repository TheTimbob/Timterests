package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"timterests/internal/server"
	"timterests/internal/storage/storagetest"
)

// protectedRoutes are the paths that must never serve content to a signed-out
// visitor. Adding an admin route without wrapping it in requireAuth should make
// this fail rather than silently expose it.
func protectedRoutes() []string {
	return []string{
		"/admin",
		"/admin/documents",
		"/admin/documents/table",
		"/admin/documents/delete",
		"/admin/upload",
		"/writer",
		"/writer/form",
		"/write",
		"/download",
		"/download/new",
		"/letters",
		"/letters/list",
		"/letter",
		"/letters/test-letter",
	}
}

func newTestServer(t *testing.T) http.Handler {
	t.Helper()

	t.Setenv("PORT", "18082")
	t.Setenv("SESSION_NAME", "test-session")
	t.Setenv("SESSION_KEY", "test-signing-key-at-least-32-chars!!")

	return server.NewServerWithStorage(storagetest.New(t, "../../storage/testdata")).Handler
}

func TestProtectedRoutesRedirectWhenSignedOut(t *testing.T) {
	handler := newTestServer(t)

	for _, route := range protectedRoutes() {
		t.Run(route, func(t *testing.T) {
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				req := httptest.NewRequestWithContext(t.Context(), method, route, nil)
				rec := httptest.NewRecorder()

				handler.ServeHTTP(rec, req)

				if rec.Code != http.StatusSeeOther {
					t.Errorf("%s %s: expected a redirect, got %d", method, route, rec.Code)
				}

				if loc := rec.Header().Get("Location"); loc != "/login" {
					t.Errorf("%s %s: expected redirect to /login, got %q", method, route, loc)
				}

				if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
					t.Errorf("%s %s: redirect must not be cached, got %q", method, route, cc)
				}
			}
		})
	}
}

// The public pages must stay reachable — the guard should not have crept onto
// anything a visitor needs.
func TestPublicRoutesStayReachable(t *testing.T) {
	handler := newTestServer(t)

	for _, route := range []string{"/articles", "/projects", "/reading-list", "/login", "/health"} {
		t.Run(route, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, route, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code == http.StatusSeeOther {
				if loc := rec.Header().Get("Location"); strings.Contains(loc, "/login") {
					t.Errorf("%s should not require signing in", route)
				}
			}
		})
	}
}
