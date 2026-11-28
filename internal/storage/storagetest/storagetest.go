// Package storagetest provides an S3-compatible stub for tests, backed by a directory on disk.
package storagetest

import (
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"timterests/internal/storage"
)

// Bucket is the only bucket name the stub answers to.
const Bucket = "bucket"

type listResult struct {
	XMLName     xml.Name     `xml:"ListBucketResult"`
	Name        string       `xml:"Name"`
	Prefix      string       `xml:"Prefix"`
	KeyCount    int          `xml:"KeyCount"`
	IsTruncated bool         `xml:"IsTruncated"`
	Contents    []listObject `xml:"Contents"`
}

type listObject struct {
	Key          string `xml:"Key"`
	LastModified string `xml:"LastModified"`
	Size         int64  `xml:"Size"`
}

// New returns storage backed by an S3 stub that serves, writes and deletes objects as files under dir.
func New(tb testing.TB, dir string) *storage.Storage {
	tb.Helper()

	srv := httptest.NewServer(handler(dir))
	tb.Cleanup(srv.Close)

	client := s3.New(s3.Options{
		Region:       "us-east-2",
		BaseEndpoint: aws.String(srv.URL),
		UsePathStyle: true,
		Credentials:  credentials.NewStaticCredentialsProvider("key", "secret", ""),
	})

	return &storage.Storage{UseS3: true, BucketName: Bucket, S3Client: client}
}

// handler implements the subset of the S3 API that storage uses.
func handler(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if bucket != Bucket {
			writeError(w, http.StatusNotFound, "NoSuchBucket")

			return
		}

		path := filepath.Join(dir, filepath.FromSlash(key))

		switch {
		case key == "" && r.Method == http.MethodHead:
			w.WriteHeader(http.StatusOK)
		case key == "" && r.Method == http.MethodGet:
			list(w, dir, r.URL.Query().Get("prefix"))
		case r.Method == http.MethodGet:
			get(w, path)
		case r.Method == http.MethodPut:
			put(w, r, path)
		case r.Method == http.MethodDelete:
			remove(w, path)
		default:
			w.WriteHeader(http.StatusNotImplemented)
		}
	})
}

// list writes every file under dir whose key starts with prefix, as ListObjectsV2 does.
func list(w http.ResponseWriter, dir, prefix string) {
	result := listResult{Name: Bucket, Prefix: prefix}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return fmt.Errorf("relative key for %s: %w", path, err)
		}

		key := filepath.ToSlash(rel)

		if !strings.HasPrefix(key, prefix) {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", path, err)
		}

		result.Contents = append(result.Contents, listObject{
			Key:          key,
			LastModified: info.ModTime().UTC().Format(time.RFC3339),
			Size:         info.Size(),
		})

		return nil
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "InternalError")

		return
	}

	result.KeyCount = len(result.Contents)

	w.Header().Set("Content-Type", "application/xml")

	err = xml.NewEncoder(w).Encode(result)
	if err != nil {
		log.Printf("storagetest: failed to write listing: %v", err)
	}
}

// get writes the file at path, or a NoSuchKey error when it is missing or a directory.
func get(w http.ResponseWriter, path string) {
	content, err := os.ReadFile(path) // #nosec G304 -- test stub reading its own fixture directory
	if err != nil {
		writeError(w, http.StatusNotFound, "NoSuchKey")

		return
	}

	_, err = w.Write(content) // #nosec G705 -- test stub returning its own fixture bytes
	if err != nil {
		log.Printf("storagetest: failed to write object: %v", err)
	}
}

// remove deletes the file at path; a missing file still succeeds, as S3 does.
func remove(w http.ResponseWriter, path string) {
	err := os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		writeError(w, http.StatusInternalServerError, "InternalError")

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// put stores the request body at path.
func put(w http.ResponseWriter, r *http.Request, path string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	err = os.MkdirAll(filepath.Dir(path), 0750)
	if err == nil {
		err = os.WriteFile(path, body, 0600)
	}

	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)

		return
	}

	w.WriteHeader(http.StatusOK)
}

// writeError sends an S3-style XML error.
func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)

	_, err := w.Write([]byte("<Error><Code>" + code + "</Code></Error>"))
	if err != nil {
		log.Printf("storagetest: failed to write error: %v", err)
	}
}

// IsolateAWSConfig points the AWS SDK at a test bucket and away from the machine's AWS profiles and credentials.
func IsolateAWSConfig(tb testing.TB) {
	tb.Helper()

	none := filepath.Join(tb.TempDir(), "none")

	tb.Setenv("AWS_BUCKET_NAME", Bucket)
	tb.Setenv("AWS_REGION", "us-east-2")
	tb.Setenv("AWS_PROFILE", "")
	tb.Setenv("AWS_CONFIG_FILE", none)
	tb.Setenv("AWS_SHARED_CREDENTIALS_FILE", none)
}
