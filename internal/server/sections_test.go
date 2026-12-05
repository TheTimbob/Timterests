package server_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"timterests/internal/auth"
	"timterests/internal/sections"
	"timterests/internal/server"
	"timterests/internal/storage/storagetest"
)

// newServerWithSettings serves a copy of the fixtures with settings written to the sections key, or
// with no settings file when settings is empty.
func newServerWithSettings(t *testing.T, settings string) http.Handler {
	t.Helper()

	t.Setenv("PORT", "18083")
	t.Setenv("SESSION_NAME", "test-session")
	t.Setenv("SESSION_KEY", "test-signing-key-at-least-32-chars!!")

	dir := t.TempDir()

	err := os.CopyFS(dir, os.DirFS("../../storage/testdata"))
	if err != nil {
		t.Fatalf("copying fixtures: %v", err)
	}

	store := storagetest.New(t, dir)

	if settings == "" {
		err = os.Remove(filepath.Join(dir, sections.Key))
	} else {
		err = store.WriteFile(t.Context(), sections.Key, []byte(settings))
	}

	if err != nil {
		t.Fatalf("setting up settings: %v", err)
	}

	return server.NewServerWithStorage(store).Handler
}

// adminCookie returns a session cookie for a signed-in admin.
func adminCookie(t *testing.T) *http.Cookie {
	t.Helper()

	a := auth.NewAuth("test-session", "test-signing-key-at-least-32-chars!!")
	rec := httptest.NewRecorder()

	err := a.SetSessionValue(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil),
		map[any]any{"email": "admin@example.com"})
	if err != nil {
		t.Fatalf("setting session: %v", err)
	}

	return rec.Result().Cookies()[0]
}

// get serves path, optionally as a signed-in admin.
func get(t *testing.T, handler http.Handler, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	if cookie != nil {
		req.AddCookie(cookie)
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	return rec
}

func TestHiddenSectionIs404AndNeverStored(t *testing.T) {
	handler := newServerWithSettings(t, "articles: admin\n")
	cookie := adminCookie(t)

	for _, path := range []string{"/articles", "/articles/list", "/articles/test-article", "/rss.xml", "/letters"} {
		t.Run(path, func(t *testing.T) {
			rec := get(t, handler, path, nil)
			if rec.Code != http.StatusNotFound {
				t.Errorf("signed out: status = %d, want 404", rec.Code)
			}

			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("signed out: Cache-Control = %q, want no-store", cc)
			}

			rec = get(t, handler, path, cookie)
			if rec.Code != http.StatusOK {
				t.Errorf("admin: status = %d, want 200", rec.Code)
			}

			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Errorf("admin: Cache-Control = %q, want no-store", cc)
			}
		})
	}
}

func TestHiddenSectionLeavesPublicPages(t *testing.T) {
	handler := newServerWithSettings(t, "projects: public\n")

	home := get(t, handler, "/", nil).Body.String()
	if strings.Contains(home, `href="/articles"`) || strings.Contains(home, `href="/rss.xml"`) {
		t.Error("expected the home page and nav not to link a hidden section or its feed")
	}

	if !strings.Contains(home, `href="/projects"`) {
		t.Error("expected the home page to keep linking public sections")
	}

	sitemap := get(t, handler, "/sitemap.xml", nil).Body.String()
	if strings.Contains(sitemap, "/articles") {
		t.Error("expected the sitemap to leave out a hidden section")
	}
}

func TestSectionsAreHiddenUnlessSetPublic(t *testing.T) {
	handler := newServerWithSettings(t, "projects: public\n")

	for path, want := range map[string]int{
		"/":         http.StatusOK,
		"/projects": http.StatusOK,
		"/articles": http.StatusNotFound,
		"/letters":  http.StatusNotFound,
	} {
		if rec := get(t, handler, path, nil); rec.Code != want {
			t.Errorf("%s: status = %d, want %d", path, rec.Code, want)
		}
	}
}

func TestMissingSettingsLeaveOnlyHome(t *testing.T) {
	handler := newServerWithSettings(t, "")

	rec := get(t, handler, "/", nil)
	if rec.Code != http.StatusOK {
		t.Errorf("/: status = %d, want 200 with no settings file", rec.Code)
	}

	if strings.Contains(rec.Body.String(), "<nav") {
		t.Error("expected no nav bars when no section is public")
	}

	for _, path := range []string{
		"/articles", "/projects", "/reading-list", "/about", "/letters", "/letters/list", "/letters/test-letter",
	} {
		if rec := get(t, handler, path, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404 with no settings file", path, rec.Code)
		}
	}
}

func TestLettersCanBeMadePublic(t *testing.T) {
	handler := newServerWithSettings(t, "letters: public\n")

	rec := get(t, handler, "/letters", nil)
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}

	if strings.Contains(rec.Body.String(), `hx-post="/logout"`) {
		t.Error("expected a public letters page to render without admin links")
	}
}

func TestAdminCanHideASection(t *testing.T) {
	handler := newServerWithSettings(t, "")

	form := url.Values{"articles": {"admin"}, "projects": {"public"}, "reading-list": {"public"},
		"about": {"public"}, "letters": {"admin"}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/admin/sections",
		strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(adminCookie(t))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="sections-form"`) {
		t.Fatalf("save: status %d, want 200 with the form", rec.Code)
	}

	if rec := get(t, handler, "/articles", nil); rec.Code != http.StatusNotFound {
		t.Errorf("/articles after hiding: status = %d, want 404", rec.Code)
	}
}
