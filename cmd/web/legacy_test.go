package web_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"timterests/cmd/web"
	"timterests/internal/model"
	"timterests/internal/service"
)

// Old ?id= links resolve to the slug URL of the same document.
func TestLegacyRedirects(t *testing.T) {
	s := testSetup(t, t.Context())
	a, addAuthCookie := testAuthentication(t)

	articles, _ := service.ListArticles(t.Context(), *s, "all")
	projects, _ := service.ListProjects(t.Context(), *s, "all")
	books, _ := service.ListBooks(t.Context(), *s, "all")
	letters, _ := service.ListLetters(t.Context(), *s, "all")

	tests := []struct {
		name     string
		doc      model.Document
		prefix   string
		redirect func(w http.ResponseWriter, r *http.Request, id string)
	}{
		{"article", articles[0].Document, "/articles/", func(w http.ResponseWriter, r *http.Request, id string) {
			web.LegacyArticleRedirect(w, r, *s, id)
		}},
		{"project", projects[0].Document, "/projects/", func(w http.ResponseWriter, r *http.Request, id string) {
			web.LegacyProjectRedirect(w, r, *s, id)
		}},
		{"book", books[0].Document, "/reading-list/", func(w http.ResponseWriter, r *http.Request, id string) {
			web.LegacyBookRedirect(w, r, *s, id)
		}},
		{"letter", letters[0].Document, "/letters/", func(w http.ResponseWriter, r *http.Request, id string) {
			web.LegacyLetterRedirect(w, r, *s, id, a)
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?id="+tt.doc.ID, nil)
			addAuthCookie(req)

			rec := httptest.NewRecorder()
			tt.redirect(rec, req, tt.doc.ID)

			if rec.Code != http.StatusMovedPermanently {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusMovedPermanently)
			}

			if loc, want := rec.Header().Get("Location"), tt.prefix+tt.doc.Slug(); loc != want {
				t.Errorf("Location = %q, want %q", loc, want)
			}
		})

		t.Run(tt.name+" unknown id", func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?id=999", nil)
			addAuthCookie(req)

			rec := httptest.NewRecorder()
			tt.redirect(rec, req, "999")

			if rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
		})
	}
}
