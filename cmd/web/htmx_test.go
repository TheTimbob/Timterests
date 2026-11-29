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
			path: "/articles/test-article",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.GetArticleHandler(rec, req, *s, "test-article")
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
			path: "/projects/test-project",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.GetProjectHandler(rec, req, *s, "test-project")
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
			path: "/reading-list/test-book",
			handler: func(rec *httptest.ResponseRecorder, req *http.Request) {
				web.GetReadingListBook(rec, req, *s, "test-book")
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
