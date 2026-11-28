package web_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"timterests/cmd/web"
	"timterests/internal/storage"
)

func TestImageHandler(t *testing.T) {
	base := t.TempDir()

	for _, name := range []string{"images/cover.png", "letters/secret.md", "prompts/system.txt"} {
		path := filepath.Join(base, name)

		err := os.MkdirAll(filepath.Dir(path), 0750)
		if err != nil {
			t.Fatalf("failed to create dir: %v", err)
		}

		err = os.WriteFile(path, []byte("content"), 0600)
		if err != nil {
			t.Fatalf("failed to write %s: %v", name, err)
		}
	}

	s := storage.Storage{UseS3: false, BaseDir: base}

	tests := []struct {
		path string
		want int
	}{
		{"/storage/images/cover.png", http.StatusOK},
		{"/storage/images/missing.png", http.StatusNotFound},
		{"/storage/letters/secret.md", http.StatusNotFound},
		{"/storage/prompts/system.txt", http.StatusNotFound},
		{"/storage/images/../letters/secret.md", http.StatusNotFound},
		{"/storage/images", http.StatusNotFound},
		{"/storage/images/", http.StatusNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
			req.URL.Path = tc.path
			rec := httptest.NewRecorder()

			web.ImageHandler(rec, req, s)

			if rec.Code != tc.want {
				t.Errorf("got %d, want %d", rec.Code, tc.want)
			}

			if tc.want != http.StatusOK && rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("error response must not be cached, got %q", rec.Header().Get("Cache-Control"))
			}
		})
	}

	t.Run("sets the image content type", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/storage/images/cover.png", nil)
		rec := httptest.NewRecorder()

		web.ImageHandler(rec, req, s)

		if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
			t.Errorf("Content-Type: got %q, want image/png", ct)
		}

		if rec.Body.String() != "content" {
			t.Errorf("unexpected body %q", rec.Body.String())
		}
	})
}
