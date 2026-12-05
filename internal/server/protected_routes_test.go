package server_test

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"timterests/internal/server"
	"timterests/internal/storage/storagetest"
)

// protectedRoutes are the method and path pairs that must never serve content to a
// signed-out visitor. Adding an admin route without wrapping it in requireAuth
// should make this fail rather than silently expose it.
func protectedRoutes() []string {
	return []string{
		"GET /admin",
		"GET /admin/documents",
		"POST /admin/sections",
		"GET /admin/documents/table",
		"POST /admin/documents/delete",
		"GET /admin/upload",
		"POST /admin/upload",
		"GET /writer",
		"GET /writer/form",
		"POST /write",
		"GET /download",
		"POST /download/new",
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
			method, path, _ := strings.Cut(route, " ")

			req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			wantCode, header := http.StatusSeeOther, "Location"
			if method == http.MethodPost {
				wantCode, header = http.StatusNoContent, "Hx-Redirect"
			}

			if rec.Code != wantCode {
				t.Errorf("expected %d, got %d", wantCode, rec.Code)
			}

			if loc := rec.Header().Get(header); loc != "/login" {
				t.Errorf("expected %s to /login, got %q", header, loc)
			}

			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("redirect must not be cached, got %q", cc)
			}
		})
	}
}

// A route only answers its own method; anything else, and any unknown path, gets the not-found page.
func TestWrongMethodAndUnknownPathAre404(t *testing.T) {
	handler := newTestServer(t)

	for _, route := range []string{
		"GET /write", "GET /admin/sections", "GET /admin/documents/delete", "GET /download/new", "POST /articles",
		"GET /logout", "GET /no-such-page",
	} {
		t.Run(route, func(t *testing.T) {
			method, path, _ := strings.Cut(route, " ")

			req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Errorf("expected 404, got %d", rec.Code)
			}
		})
	}
}

func TestNotFoundLogsMethodAndPath(t *testing.T) {
	handler := newTestServer(t)

	var buf bytes.Buffer

	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/no-such-page?token=secret", nil)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	output := buf.String()
	if !strings.Contains(output, `GET "/no-such-page"`) {
		t.Errorf("expected the warning to name the method and path, got: %s", output)
	}

	if strings.Contains(output, "token") {
		t.Errorf("expected the warning to leave out the query string, got: %s", output)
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
