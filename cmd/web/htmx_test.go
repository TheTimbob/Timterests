package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"timterests/cmd/web"
)

// TestIsHTMXRequest verifies that HTMX request detection is accurate.
func TestIsHTMXRequest(t *testing.T) {
	t.Parallel()

	t.Run("returns true when HX-Request header is present", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/articles", nil)
		req.Header.Set("Hx-Request", "true")

		if !web.IsHTMXRequest(req) {
			t.Error("expected IsHTMXRequest to return true, got false")
		}
	})

	t.Run("returns false when HX-Request header is absent (back button / direct nav)", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/articles", nil)

		if web.IsHTMXRequest(req) {
			t.Error("expected IsHTMXRequest to return false, got true")
		}
	})

	t.Run("returns false for non-true HX-Request value", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/articles", nil)
		req.Header.Set("Hx-Request", "false")

		if web.IsHTMXRequest(req) {
			t.Error("expected IsHTMXRequest to return false for 'false' value, got true")
		}
	})
}

// TestSetPartialResponseHeaders verifies that partial responses get cache-prevention headers.
func TestSetPartialResponseHeaders(t *testing.T) {
	t.Parallel()

	t.Run("sets Cache-Control no-store header", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		web.SetPartialResponseHeaders(rec)

		cacheControl := rec.Header().Get("Cache-Control")
		if cacheControl == "" {
			t.Error("expected Cache-Control header to be set, but it was empty")
		}

		// Must contain no-store to prevent back-button from serving cached partial
		if !strings.Contains(cacheControl, "no-store") {
			t.Errorf("expected Cache-Control to contain 'no-store', got %q", cacheControl)
		}
	})

	t.Run("sets Vary header for HX-Request", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		web.SetPartialResponseHeaders(rec)

		vary := rec.Header().Get("Vary")
		if !strings.Contains(vary, "HX-Request") {
			t.Errorf("expected Vary to contain 'HX-Request', got %q", vary)
		}
	})

	t.Run("does not append to Vary: * (RFC 7231 terminal value)", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		rec.Header().Set("Vary", "*")
		web.SetPartialResponseHeaders(rec)

		vary := rec.Header().Get("Vary")
		if vary != "*" {
			t.Errorf("expected Vary to remain '*' when pre-set, got %q", vary)
		}
	})

	t.Run("does not duplicate HX-Request in Vary when already present", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		rec.Header().Set("Vary", "Accept-Encoding, HX-Request")
		web.SetPartialResponseHeaders(rec)

		vary := rec.Header().Get("Vary")
		count := strings.Count(vary, "HX-Request")

		if count != 1 {
			t.Errorf("expected exactly one HX-Request in Vary, got %d in %q", count, vary)
		}
	})
}

// TestSetVaryHeader verifies the standalone Vary-header helper used for all responses.
func TestSetVaryHeader(t *testing.T) {
	t.Parallel()

	t.Run("sets Vary: HX-Request when header is absent", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		web.SetVaryHeader(rec)

		if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "HX-Request") {
			t.Errorf("expected Vary to contain 'HX-Request', got %q", vary)
		}
	})

	t.Run("does not duplicate HX-Request when already present", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		rec.Header().Set("Vary", "Accept-Encoding, HX-Request")
		web.SetVaryHeader(rec)

		vary := rec.Header().Get("Vary")
		if count := strings.Count(vary, "HX-Request"); count != 1 {
			t.Errorf("expected exactly one HX-Request in Vary, got %d in %q", count, vary)
		}
	})

	t.Run("does not append to Vary: * (RFC 7231 terminal value)", func(t *testing.T) {
		t.Parallel()

		rec := httptest.NewRecorder()
		rec.Header().Set("Vary", "*")
		web.SetVaryHeader(rec)

		if vary := rec.Header().Get("Vary"); vary != "*" {
			t.Errorf("expected Vary to remain '*', got %q", vary)
		}
	})
}

// Page routes return the same full page whether or not htmx made the request (boosted navigation does).
func TestPageRoutesIgnoreHXRequest(t *testing.T) {
	s := testSetup(t, context.Background())
	_, addAuthCookie := testAuthentication(t)

	routes := []struct {
		name    string
		handler func(rec *httptest.ResponseRecorder, req *http.Request)
		path    string
	}{
		{
			name: "articles list",
			path: "/articles",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.ArticlesPageHandler(rec, req, *s, "all", "list")
			},
		},
		{
			name: "article detail",
			path: "/article?id=0",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.GetArticleHandler(rec, req, *s, "0")
			},
		},
		{
			name: "projects list",
			path: "/projects",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.ProjectsPageHandler(rec, req, *s, "all", "list")
			},
		},
		{
			name: "project detail",
			path: "/project?id=0",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.GetProjectHandler(rec, req, *s, "0")
			},
		},
		{
			name: "reading list",
			path: "/reading-list",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.ReadingListPageHandler(rec, req, *s, "all", "list")
			},
		},
		{
			name: "book detail",
			path: "/book?id=0",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.GetReadingListBook(rec, req, *s, "0")
			},
		},
	}

	for _, route := range routes {
		for _, hx := range []string{"", "true"} {
			t.Run(route.name+" - HX-Request "+strconv.Quote(hx)+" returns full page", func(t *testing.T) {
				t.Parallel()

				req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, route.path, nil)
				addAuthCookie(req)
				req.Header.Set("Hx-Request", hx)

				rec := httptest.NewRecorder()

				route.handler(rec, req)

				body := rec.Body.String()
				if !strings.Contains(body, "<title>") || !strings.Contains(body, "<html") {
					t.Errorf("%s: expected a full page, got a partial", route.name)
				}
			})
		}
	}
}
