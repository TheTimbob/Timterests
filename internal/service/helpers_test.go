package service_test

import (
	"context"
	"testing"

	"timterests/internal/storage"
	"timterests/internal/storage/storagetest"
)

// testSetup returns storage serving the shared testdata fixtures through the S3 stub.
func testSetup(t *testing.T, _ context.Context) *storage.Storage {
	t.Helper()

	return storagetest.New(t, "../../storage/testdata")
}
