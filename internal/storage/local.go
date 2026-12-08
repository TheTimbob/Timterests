package storage

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// LocalBucket is the only bucket name the local S3 stub answers to.
const LocalBucket = "bucket"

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

// newLocalStorage serves the bucket from files under dir through an S3 stub on a loopback port.
func newLocalStorage(ctx context.Context, dir string) (*Storage, error) {
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") != "" {
		return nil, errors.New("LOCAL_STORAGE_DIR is for local dev and cannot be used on Lambda")
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open local storage dir: %w", err)
	}

	var lc net.ListenConfig

	listener, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen for local storage: %w", err)
	}

	srv := &http.Server{
		Handler:           sameHost(listener.Addr().String(), LocalHandler(root)),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		err := srv.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("storage: local stub stopped: %v", err)
		}
	}()

	log.Printf("storage: serving content from %s", dir)

	return NewLocalClient("http://" + listener.Addr().String()), nil
}

// NewLocalClient returns storage that talks to the local S3 stub at endpoint.
func NewLocalClient(endpoint string) *Storage {
	client := s3.New(s3.Options{
		Region:       "us-east-2",
		BaseEndpoint: aws.String(endpoint),
		UsePathStyle: true,
		Credentials:  credentials.NewStaticCredentialsProvider("key", "secret", ""),
	})

	return &Storage{BucketName: LocalBucket, S3Client: client}
}

// sameHost refuses requests addressed to any host but addr, so a rebound name can't reach the stub.
func sameHost(addr string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr {
			writeError(w, http.StatusForbidden, "AccessDenied")

			return
		}

		next.ServeHTTP(w, r)
	})
}

// LocalHandler implements the subset of the S3 API that storage uses, serving objects as files kept inside root.
func LocalHandler(root *os.Root) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bucket, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if bucket != LocalBucket {
			writeError(w, http.StatusNotFound, "NoSuchBucket")

			return
		}

		path := filepath.FromSlash(key)

		switch {
		case key == "" && r.Method == http.MethodHead:
			w.WriteHeader(http.StatusOK)
		case key == "" && r.Method == http.MethodGet:
			list(w, root, r.URL.Query().Get("prefix"))
		case r.Method == http.MethodGet:
			get(w, root, path)
		case r.Method == http.MethodPut:
			put(w, r, root, path)
		case r.Method == http.MethodDelete:
			remove(w, root, path)
		default:
			w.WriteHeader(http.StatusNotImplemented)
		}
	})
}

// list writes every file under root whose key starts with prefix, as ListObjectsV2 does.
func list(w http.ResponseWriter, root *os.Root, prefix string) {
	result := listResult{Name: LocalBucket, Prefix: prefix}

	err := fs.WalkDir(root.FS(), ".", func(key string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() || !strings.HasPrefix(key, prefix) {
			return err
		}

		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", key, err)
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
		log.Printf("storage: failed to write listing: %v", err)
	}
}

// get writes the file at path, or a NoSuchKey error when it is missing or a directory.
func get(w http.ResponseWriter, root *os.Root, path string) {
	content, err := root.ReadFile(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "NoSuchKey")

		return
	}

	_, err = w.Write(content) // #nosec G705 -- returns the stored object's bytes, as S3 does
	if err != nil {
		log.Printf("storage: failed to write object: %v", err)
	}
}

// remove deletes the file at path; a missing file still succeeds, as S3 does.
func remove(w http.ResponseWriter, root *os.Root, path string) {
	err := root.Remove(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		writeError(w, http.StatusInternalServerError, "InternalError")

		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// put stores the request body at path.
func put(w http.ResponseWriter, r *http.Request, root *os.Root, path string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	err = root.MkdirAll(filepath.Dir(path), 0750)
	if err == nil {
		err = root.WriteFile(path, body, 0600)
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
		log.Printf("storage: failed to write error: %v", err)
	}
}
