package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"timterests/internal/server"
	"timterests/internal/storage/storagetest"
)

func TestHealthHandlerSkipsStorage(t *testing.T) {
	isolateWorkingDir(t)

	st := storagetest.New(t, t.TempDir())
	st.BucketName = "missing"
	s := &server.Server{Storage: st}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	s.HealthHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("expected status 200 with storage unreachable, got %d", rec.Code)
	}

	if got := rec.Body.String(); got != `{"status":"ok"}` {
		t.Errorf("expected {\"status\":\"ok\"}, got %s", got)
	}
}
