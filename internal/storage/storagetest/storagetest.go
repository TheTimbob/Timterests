// Package storagetest provides an S3-compatible stub for tests, backed by a directory on disk.
package storagetest

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"timterests/internal/storage"
)

// Bucket is the only bucket name the stub answers to.
const Bucket = storage.LocalBucket

// New returns storage backed by an S3 stub that serves, writes and deletes objects as files under dir.
func New(tb testing.TB, dir string) *storage.Storage {
	tb.Helper()

	root, err := os.OpenRoot(dir)
	if err != nil {
		tb.Fatal(err)
	}

	srv := httptest.NewServer(storage.LocalHandler(root))

	tb.Cleanup(func() {
		srv.Close()

		err := root.Close()
		if err != nil {
			tb.Error(err)
		}
	})

	return storage.NewLocalClient(srv.URL)
}

// IsolateAWSConfig points the AWS SDK at a test bucket, away from the machine's AWS config and local content.
func IsolateAWSConfig(tb testing.TB) {
	tb.Helper()

	none := filepath.Join(tb.TempDir(), "none")

	tb.Setenv("AWS_BUCKET_NAME", Bucket)
	tb.Setenv("AWS_REGION", "us-east-2")
	tb.Setenv("AWS_PROFILE", "")
	tb.Setenv("AWS_CONFIG_FILE", none)
	tb.Setenv("AWS_SHARED_CREDENTIALS_FILE", none)
	tb.Setenv("LOCAL_STORAGE_DIR", "")
}
