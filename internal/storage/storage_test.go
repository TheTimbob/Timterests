package storage_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"timterests/internal/model"
	"timterests/internal/storage"
	"timterests/internal/storage/storagetest"
)

func TestStorage(t *testing.T) {
	t.Parallel()

	t.Run("decode yaml document", func(t *testing.T) {
		t.Parallel()

		var (
			document model.Document
			filename = "document.yaml"
		)

		fs := &fstest.MapFS{
			filename: getYAMLDocument(),
		}

		file, err := fs.Open(filename)
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}

		err = storage.DecodeFile(file, &document)
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}

		expectedTitle := "Test Document"
		if document.Title != expectedTitle {
			t.Errorf("Expected title '%s', got %v", expectedTitle, document.Title)
		}

		expectedPreview := "A brief preview."
		if document.Preview != expectedPreview {
			t.Errorf("Expected preview %q, got %q", expectedPreview, document.Preview)
		}
	})

	t.Run("render markdown document keeps body out of the metadata", func(t *testing.T) {
		t.Parallel()

		formData := map[string]any{
			"title":    "Test Document",
			"subtitle": "Test Subtitle",
			"preview":  "A brief preview.",
			"body":     "Test Body content.",
			"tags":     []string{"test", "document"},
		}

		meta, _, err := storage.RenderMarkdownDocument(formData)
		if err != nil {
			t.Fatalf("Expected no error, got %v", err)
		}

		if strings.Contains(string(meta), "Test Body content.") {
			t.Errorf("Expected body to be excluded from metadata, got: %s", meta)
		}
	})

	t.Run("render and re-read yaml metadata", func(t *testing.T) {
		t.Parallel()

		formData := map[string]any{
			"title":    "Round Trip",
			"subtitle": "Subtitle",
			"preview":  "Preview text.",
			"body":     "Body content here.",
		}

		meta, _, err := storage.RenderMarkdownDocument(formData)
		if err != nil {
			t.Fatalf("Expected no error rendering, got %v", err)
		}

		var doc model.Document

		err = storage.DecodeFile(bytes.NewReader(meta), &doc)
		if err != nil {
			t.Fatalf("Expected no error decoding, got %v", err)
		}

		if doc.Title != "Round Trip" {
			t.Errorf("Expected title 'Round Trip', got %q", doc.Title)
		}

		if doc.Preview != "Preview text." {
			t.Errorf("Expected preview 'Preview text.', got %q", doc.Preview)
		}
	})

	t.Run("render markdown body", func(t *testing.T) {
		t.Parallel()

		formData := map[string]any{
			"title":    "Body Test",
			"subtitle": "Sub",
			"body":     "The actual body content.",
		}

		_, content, err := storage.RenderMarkdownDocument(formData)
		if err != nil {
			t.Fatalf("Expected no error rendering, got %v", err)
		}

		if !strings.Contains(string(content), "The actual body content.") {
			t.Errorf("Markdown file does not contain expected body, got: %s", string(content))
		}

		if !strings.HasPrefix(string(content), "# Body Test") {
			t.Errorf("Markdown file should start with title header, got: %s", string(content))
		}
	})

	t.Run("render markdown document escapes html", func(t *testing.T) {
		t.Parallel()

		formData := map[string]any{
			"title":    `<script>alert("title")</script>`,
			"subtitle": `<img src=x onerror=alert("subtitle")>`,
			"body":     `<script>alert("body")</script>`,
		}

		_, content, err := storage.RenderMarkdownDocument(formData)
		if err != nil {
			t.Fatalf("Expected no error rendering, got %v", err)
		}

		body := string(content)

		if strings.Contains(body, "<script>") || strings.Contains(body, "<img") {
			t.Fatalf("Expected markdown file to escape raw HTML, got: %s", body)
		}

		if !strings.Contains(body, "&lt;script&gt;alert(&#34;body&#34;)&lt;/script&gt;") {
			t.Errorf("Expected escaped body HTML, got: %s", body)
		}
	})
}

func TestFormatFileSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		size     int64
		expected string
	}{
		{"zero bytes", 0, "0 B"},
		{"small file", 512, "512 B"},
		{"exactly 1KB boundary", 1024, "1.0 KB"},
		{"kilobytes", 2048, "2.0 KB"},
		{"fractional KB", 1536, "1.5 KB"},
		{"large file", 1048576, "1024.0 KB"},
		{"just under 1KB", 1023, "1023 B"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			result := storage.FormatFileSize(tc.size)
			if result != tc.expected {
				t.Errorf("FormatFileSize(%d) = %q, want %q", tc.size, result, tc.expected)
			}
		})
	}
}

func TestValidateKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		key   string
		valid bool
	}{
		{"relative key", "articles/test.md", true},
		{"absolute path", "/etc/passwd", false},
		{"parent traversal", "../../../etc/passwd", false},
		{"empty key", "", false},
		{"doubled slash", "articles//x.yaml", false},
		{"dot segment", "articles/./x.yaml", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := storage.ValidateKey(tc.key)
			if (err == nil) != tc.valid {
				t.Errorf("ValidateKey(%q) error = %v, want valid=%v", tc.key, err, tc.valid)
			}
		})
	}
}

func TestDecodeFileError(t *testing.T) {
	t.Parallel()

	t.Run("returns error for invalid yaml", func(t *testing.T) {
		t.Parallel()

		invalidYAML := strings.NewReader(":\n  invalid:\n  - [broken")

		var doc model.Document

		err := storage.DecodeFile(invalidYAML, &doc)
		if err == nil {
			t.Error("expected error for invalid YAML")
		}
	})
}

func TestListObjects(t *testing.T) {
	t.Parallel()

	t.Run("lists files sorted by modified date descending", func(t *testing.T) {
		t.Parallel()

		bucketDir := t.TempDir()
		subDir := filepath.Join(bucketDir, "articles")

		err := os.MkdirAll(subDir, 0750)
		if err != nil {
			t.Fatalf("failed to create subdir: %v", err)
		}

		for _, name := range []string{"alpha.yaml", "bravo.yaml"} {
			err := os.WriteFile(filepath.Join(subDir, name), []byte("title: "+name), 0600)
			if err != nil {
				t.Fatalf("failed to write %s: %v", name, err)
			}
		}

		older := time.Now().Add(-2 * time.Hour)
		newer := time.Now().Add(-1 * time.Hour)

		err = os.Chtimes(filepath.Join(subDir, "alpha.yaml"), older, older)
		if err != nil {
			t.Fatalf("failed to set mod time for alpha: %v", err)
		}

		err = os.Chtimes(filepath.Join(subDir, "bravo.yaml"), newer, newer)
		if err != nil {
			t.Fatalf("failed to set mod time for bravo: %v", err)
		}

		s := storagetest.New(t, bucketDir)

		objects, err := s.ListObjects(context.Background(), "articles")
		if err != nil {
			t.Fatalf("ListObjects error: %v", err)
		}

		if len(objects) != 2 {
			t.Fatalf("expected 2 objects, got %d", len(objects))
		}

		if objects[0].LastModified.Before(*objects[1].LastModified) {
			t.Errorf("expected descending order: first=%v should be after second=%v",
				objects[0].LastModified, objects[1].LastModified)
		}
	})

	t.Run("ignores empty folders", func(t *testing.T) {
		t.Parallel()

		bucketDir := t.TempDir()
		subDir := filepath.Join(bucketDir, "projects")

		err := os.MkdirAll(filepath.Join(subDir, "nested"), 0750)
		if err != nil {
			t.Fatalf("failed to create nested dir: %v", err)
		}

		err = os.WriteFile(filepath.Join(subDir, "only-file.yaml"), []byte("title: Test"), 0600)
		if err != nil {
			t.Fatalf("failed to write file: %v", err)
		}

		s := storagetest.New(t, bucketDir)

		objects, err := s.ListObjects(context.Background(), "projects")
		if err != nil {
			t.Fatalf("ListObjects error: %v", err)
		}

		if len(objects) != 1 {
			t.Errorf("expected 1 object, got %d", len(objects))
		}
	})

	t.Run("returns nothing for an empty prefix", func(t *testing.T) {
		t.Parallel()

		s := storagetest.New(t, t.TempDir())

		objects, err := s.ListObjects(context.Background(), "new-type")
		if err != nil {
			t.Fatalf("ListObjects error: %v", err)
		}

		if len(objects) != 0 {
			t.Errorf("expected 0 objects, got %d", len(objects))
		}
	})
}

func TestGetFile(t *testing.T) {
	t.Parallel()

	t.Run("reads an existing object", func(t *testing.T) {
		t.Parallel()

		bucketDir := t.TempDir()
		articlesDir := filepath.Join(bucketDir, "articles")

		err := os.MkdirAll(articlesDir, 0750)
		if err != nil {
			t.Fatalf("failed to create dir: %v", err)
		}

		err = os.WriteFile(filepath.Join(articlesDir, "test.yaml"), []byte("title: Hello"), 0600)
		if err != nil {
			t.Fatalf("failed to write file: %v", err)
		}

		s := storagetest.New(t, bucketDir)

		file, err := s.GetFile(context.Background(), "articles/test.yaml")
		if err != nil {
			t.Fatalf("GetFile error: %v", err)
		}
		defer file.Close()

		content, err := io.ReadAll(file)
		if err != nil {
			t.Fatalf("failed to read file: %v", err)
		}

		if string(content) != "title: Hello" {
			t.Errorf("expected 'title: Hello', got %q", string(content))
		}
	})

	t.Run("returns ErrNotFound for nonexistent file", func(t *testing.T) {
		t.Parallel()

		s := storagetest.New(t, t.TempDir())

		_, err := s.GetFile(context.Background(), "articles/missing.yaml")
		if !errors.Is(err, storage.ErrNotFound) {
			t.Errorf("expected ErrNotFound, got %v", err)
		}
	})
}

func TestWriteAndDelete(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := storagetest.New(t, dir)

	err := s.WriteFile(t.Context(), "articles/new.yaml", []byte("title: New"))
	if err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}

	err = s.WriteFile(t.Context(), "articles/new.md", []byte("# New"))
	if err != nil {
		t.Fatalf("WriteFile error: %v", err)
	}

	written, err := os.ReadFile(filepath.Join(dir, "articles", "new.yaml"))
	if err != nil || string(written) != "title: New" {
		t.Errorf("expected yaml uploaded, got %q (%v)", written, err)
	}

	err = s.DeleteDocument(t.Context(), "articles/new.yaml")
	if err != nil {
		t.Fatalf("DeleteDocument error: %v", err)
	}

	for _, name := range []string{"new.yaml", "new.md"} {
		_, err = os.Stat(filepath.Join(dir, "articles", name))
		if !os.IsNotExist(err) {
			t.Errorf("expected %s deleted", name)
		}
	}
}

func TestGetImage(t *testing.T) {
	t.Parallel()

	t.Run("returns web path", func(t *testing.T) {
		t.Parallel()

		s := storagetest.New(t, t.TempDir())

		result, err := s.GetImage("images/photo.jpg")
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		expected := "/storage/images/photo.jpg"
		if result != expected {
			t.Errorf("expected %q, got %q", expected, result)
		}
	})

	t.Run("returns error for path traversal", func(t *testing.T) {
		t.Parallel()

		s := storagetest.New(t, t.TempDir())

		_, err := s.GetImage("../etc/passwd")
		if err == nil {
			t.Error("expected error for path traversal, got nil")
		}
	})
}

func TestGetPreparedFile(t *testing.T) {
	t.Parallel()

	bucketDir := t.TempDir()
	articlesDir := filepath.Join(bucketDir, "articles")

	err := os.MkdirAll(articlesDir, 0750)
	if err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}

	yamlContent := "title: Decoded Doc\nsubtitle: Sub\npreview: Preview text.\n"

	err = os.WriteFile(filepath.Join(articlesDir, "doc.yaml"), []byte(yamlContent), 0600)
	if err != nil {
		t.Fatalf("failed to write yaml: %v", err)
	}

	s := storagetest.New(t, bucketDir)

	t.Run("GetPreparedFile decodes yaml", func(t *testing.T) {
		t.Parallel()

		var doc model.Document

		err := s.GetPreparedFile(context.Background(), "articles/doc.yaml", &doc)
		if err != nil {
			t.Fatalf("GetPreparedFile error: %v", err)
		}

		if doc.Title != "Decoded Doc" {
			t.Errorf("expected title 'Decoded Doc', got %q", doc.Title)
		}
	})
}

func TestGetDocumentBody(t *testing.T) {
	t.Parallel()

	bucketDir := t.TempDir()
	articlesDir := filepath.Join(bucketDir, "articles")

	err := os.MkdirAll(articlesDir, 0750)
	if err != nil {
		t.Fatalf("failed to create dir: %v", err)
	}

	mdContent := "# Test Article\n\nSome **bold** text."

	err = os.WriteFile(filepath.Join(articlesDir, "test.md"), []byte(mdContent), 0600)
	if err != nil {
		t.Fatalf("failed to write md file: %v", err)
	}

	s := storagetest.New(t, bucketDir)

	t.Run("GetDocumentBodyRaw returns raw markdown", func(t *testing.T) {
		t.Parallel()

		raw, err := s.GetDocumentBodyRaw(context.Background(), "articles/test.yaml")
		if err != nil {
			t.Fatalf("GetDocumentBodyRaw error: %v", err)
		}

		if raw != mdContent {
			t.Errorf("expected raw markdown %q, got %q", mdContent, raw)
		}
	})

	t.Run("GetDocumentBody returns HTML", func(t *testing.T) {
		t.Parallel()

		html, err := s.GetDocumentBody(context.Background(), "articles/test.yaml")
		if err != nil {
			t.Fatalf("GetDocumentBody error: %v", err)
		}

		if !strings.Contains(html, "<strong>bold</strong>") {
			t.Errorf("expected HTML with <strong>, got %q", html)
		}

		if !strings.Contains(html, `class="category-title"`) {
			t.Errorf("expected styled h1, got %q", html)
		}
	})

	t.Run("GetDocumentBody returns error for missing file", func(t *testing.T) {
		t.Parallel()

		_, err := s.GetDocumentBody(context.Background(), "articles/nonexistent.yaml")
		if err == nil {
			t.Error("expected error for missing markdown file")
		}
	})
}

func getYAMLDocument() *fstest.MapFile {
	return &fstest.MapFile{
		Data: []byte(
			"title: Test Document\nsubtitle: Test Subtitle\n" +
				"preview: A brief preview.\ntags:\n  - test\n  - document\n",
		),
	}
}

func TestNewStorage(t *testing.T) {
	t.Run("requires a bucket and region", func(t *testing.T) {
		storagetest.IsolateAWSConfig(t)
		t.Setenv("AWS_BUCKET_NAME", "")
		t.Setenv("AWS_REGION", "")

		_, err := storage.NewStorage(t.Context())
		if err == nil {
			t.Error("expected an error without bucket config")
		}
	})

	t.Run("connects to the configured bucket", func(t *testing.T) {
		storagetest.IsolateAWSConfig(t)

		s, err := storage.NewStorage(t.Context())
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		if s.BucketName != "bucket" || s.S3Client == nil {
			t.Errorf("expected bucket and client set, got %+v", s)
		}
	})

	t.Run("serves files from LOCAL_STORAGE_DIR without AWS config", func(t *testing.T) {
		storagetest.IsolateAWSConfig(t)
		t.Setenv("AWS_BUCKET_NAME", "")
		t.Setenv("AWS_REGION", "")

		dir := t.TempDir()
		t.Setenv("LOCAL_STORAGE_DIR", dir)

		s, err := storage.NewStorage(t.Context())
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}

		err = s.WriteFile(t.Context(), "articles/hello.md", []byte("hello"))
		if err != nil {
			t.Fatalf("expected put to succeed, got %v", err)
		}

		content, err := os.ReadFile(filepath.Join(dir, "articles", "hello.md"))
		if err != nil || string(content) != "hello" {
			t.Errorf("expected the object written to disk, got %q, %v", content, err)
		}
	})

	t.Run("refuses LOCAL_STORAGE_DIR on Lambda", func(t *testing.T) {
		storagetest.IsolateAWSConfig(t)
		t.Setenv("LOCAL_STORAGE_DIR", t.TempDir())
		t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "timterests")

		_, err := storage.NewStorage(t.Context())
		if err == nil {
			t.Error("expected an error on Lambda")
		}
	})

	t.Run("rejects a missing LOCAL_STORAGE_DIR", func(t *testing.T) {
		storagetest.IsolateAWSConfig(t)
		t.Setenv("LOCAL_STORAGE_DIR", filepath.Join(t.TempDir(), "missing"))

		_, err := storage.NewStorage(t.Context())
		if err == nil {
			t.Error("expected an error for a missing directory")
		}
	})
}

func TestLocalHandlerKeepsKeysInsideDir(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "content")

	err := os.Mkdir(dir, 0750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(parent, "secret.txt"), []byte("secret"), 0600)
	if err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/bucket/..%2Fsecret.txt", nil)
	storage.LocalHandler(root).ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("expected a key outside the dir to be refused, got %d %q", rec.Code, rec.Body.String())
	}
}
