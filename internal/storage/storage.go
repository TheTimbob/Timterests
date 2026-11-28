package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"gopkg.in/yaml.v2"
)

// ErrNotFound is returned when a requested key does not exist.
var ErrNotFound = errors.New("not found")

// Storage reads and writes content in an S3 bucket.
type Storage struct {
	BucketName string
	S3Client   *s3.Client
}

// NewStorage connects to the bucket named by AWS_BUCKET_NAME in AWS_REGION.
func NewStorage(ctx context.Context) (*Storage, error) {
	bucketName := os.Getenv("AWS_BUCKET_NAME")
	region := os.Getenv("AWS_REGION")

	if bucketName == "" || region == "" {
		return nil, errors.New("AWS_BUCKET_NAME or AWS_REGION is not set in the environment variables")
	}

	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, fmt.Errorf("unable to load SDK config, %w", err)
	}

	return &Storage{
		BucketName: bucketName,
		S3Client:   s3.NewFromConfig(cfg),
	}, nil
}

// ListObjects lists every object under prefix, newest first.
func (s *Storage) ListObjects(ctx context.Context, prefix string) ([]types.Object, error) {
	var (
		err     error
		output  *s3.ListObjectsV2Output
		objects []types.Object
	)

	input := &s3.ListObjectsV2Input{
		Bucket: aws.String(s.BucketName),
		Prefix: aws.String(prefix),
	}

	objectPaginator := s3.NewListObjectsV2Paginator(s.S3Client, input)
	for objectPaginator.HasMorePages() {
		output, err = objectPaginator.NextPage(ctx)
		if err != nil {
			var noBucket *types.NoSuchBucket
			if errors.As(err, &noBucket) {
				log.Printf("Bucket %s does not exist.\n", s.BucketName)

				return nil, noBucket
			}

			return nil, fmt.Errorf("listing S3 objects: %w", err)
		}

		objects = append(objects, output.Contents...)
	}

	// Default sort objects by date, from most current to least current
	sort.Slice(objects, func(i, j int) bool {
		return objects[i].LastModified.After(*objects[j].LastModified)
	})

	return objects, nil
}

// GetFile streams the object at key from S3.
func (s *Storage) GetFile(ctx context.Context, key string) (io.ReadCloser, error) {
	err := ValidateKey(key)
	if err != nil {
		return nil, err
	}

	result, err := s.S3Client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.BucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		var noKey *types.NoSuchKey
		if errors.As(err, &noKey) {
			return nil, fmt.Errorf("%w: %s", ErrNotFound, key)
		}

		return nil, fmt.Errorf("getting %s from S3: %w", key, err)
	}

	return result.Body, nil
}

// CloseLogged closes c and logs any error, for use in defer.
func CloseLogged(c io.Closer, key string) {
	err := c.Close()
	if err != nil {
		log.Printf("failed to close %s: %v", key, err)
	}
}

// GetPreparedFile retrieves a file and decodes it.
func (s *Storage) GetPreparedFile(ctx context.Context, key string, document any) error {
	file, err := s.GetFile(ctx, key)
	if err != nil {
		return err
	}
	defer CloseLogged(file, key)

	err = DecodeFile(file, document)
	if err != nil {
		return fmt.Errorf("failed to decode %s: %w", key, err)
	}

	return nil
}

// GetImage returns the URL path an image is served from.
func (s *Storage) GetImage(imageName string) (string, error) {
	err := ValidateKey(imageName)
	if err != nil {
		return "", err
	}

	return "/storage/" + imageName, nil
}

// HealthResult holds the structured health check response.
type HealthResult struct {
	Status    string            `json:"status"`
	Timestamp string            `json:"ts"`
	Checks    map[string]string `json:"checks"`
}

// Healthy returns true when overall status is "ok".
func (h HealthResult) Healthy() bool {
	return h.Status == "ok"
}

// Health checks storage connectivity.
func (s *Storage) Health() HealthResult {
	checks := make(map[string]string)
	healthy := true

	checks["storage"] = s.checkStorage()
	if checks["storage"] != "ok" {
		healthy = false
	}

	status := "ok"
	if !healthy {
		status = "degraded"
	}

	return HealthResult{
		Status:    status,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Checks:    checks,
	}
}

// checkStorage reports whether the bucket is reachable, giving up after a few seconds.
func (s *Storage) checkStorage() string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := s.S3Client.HeadBucket(ctx, &s3.HeadBucketInput{
		Bucket: aws.String(s.BucketName),
	})
	if err != nil {
		log.Printf("health: S3 connection down: %v", err)

		return fmt.Sprintf("error: %v", err)
	}

	return "ok"
}

// ValidateKey rejects empty, absolute, traversing and non-canonical keys.
func ValidateKey(key string) error {
	if !filepath.IsLocal(key) || path.Clean(key) != key {
		return fmt.Errorf("invalid key: %s", key)
	}

	return nil
}

// --- Helpers ---

// DecodeFile decodes a YAML file into the provided output structure.
func DecodeFile(file io.Reader, out any) error {
	decoder := yaml.NewDecoder(file)

	err := decoder.Decode(out)
	if err != nil {
		log.Printf("Failed to decode file: %v", err)

		return fmt.Errorf("decode error: %w", err)
	}

	return nil
}

// GetDocumentBodyRaw reads the Markdown body file paired with yamlKey and returns raw markdown.
// The body file is expected at the same path as yamlKey but with a .md extension.
func (s *Storage) GetDocumentBodyRaw(ctx context.Context, yamlKey string) (string, error) {
	mdKey := strings.TrimSuffix(yamlKey, ".yaml") + ".md"

	file, err := s.GetFile(ctx, mdKey)
	if err != nil {
		return "", fmt.Errorf("failed to get body file %s: %w", mdKey, err)
	}
	defer CloseLogged(file, mdKey)

	content, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("failed to read body: %w", err)
	}

	return string(content), nil
}

// WriteFile stores raw bytes at key in S3.
func (s *Storage) WriteFile(ctx context.Context, key string, content []byte) error {
	err := ValidateKey(key)
	if err != nil {
		return err
	}

	_, err = s.S3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.BucketName),
		Key:    aws.String(key),
		Body:   bytes.NewReader(content),
	})
	if err != nil {
		return fmt.Errorf("failed to upload %s: %w", key, err)
	}

	return nil
}

// DeleteDocument removes both halves of a document — the .yaml metadata and the
// .md body.
//
// A missing file is not an error: the goal is that the document is gone, and a
// half-written document must still be removable. S3 already treats deleting a
// missing key as success.
func (s *Storage) DeleteDocument(ctx context.Context, yamlKey string) error {
	mdKey := strings.TrimSuffix(yamlKey, ".yaml") + ".md"

	for _, key := range []string{yamlKey, mdKey} {
		err := s.deleteObject(ctx, key)
		if err != nil {
			return err
		}
	}

	return nil
}

// deleteObject removes key from the bucket.
func (s *Storage) deleteObject(ctx context.Context, key string) error {
	err := ValidateKey(key)
	if err != nil {
		return err
	}

	_, err = s.S3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.BucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("failed to delete %s from S3: %w", key, err)
	}

	return nil
}

// GetDocumentBody reads the Markdown body file paired with yamlKey, converts it to HTML, and returns it.
// The body file is expected at the same path as yamlKey but with a .md extension.
func (s *Storage) GetDocumentBody(ctx context.Context, yamlKey string) (string, error) {
	mdKey := strings.TrimSuffix(yamlKey, ".yaml") + ".md"

	file, err := s.GetFile(ctx, mdKey)
	if err != nil {
		return "", fmt.Errorf("failed to get body file %s: %w", mdKey, err)
	}
	defer CloseLogged(file, mdKey)

	content, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("failed to read body: %w", err)
	}

	html, err := MarkdownToHTML(content)
	if err != nil {
		return "", err
	}

	return html, nil
}

// FormatFileSize formats a byte count as a human-readable string.
func FormatFileSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}

	return fmt.Sprintf("%.1f KB", float64(size)/1024)
}

// RenderMarkdownDocument splits formData into YAML metadata and a Markdown body, the two halves of a document.
func RenderMarkdownDocument(formData map[string]any) ([]byte, []byte, error) {
	var body string

	if bodyVal, exists := formData["body"]; exists {
		var ok bool

		body, ok = bodyVal.(string)
		if !ok {
			return nil, nil, fmt.Errorf("RenderMarkdownDocument: body must be a string, got %T", bodyVal)
		}
	}

	metaData := make(map[string]any, len(formData))
	for k, v := range formData {
		if k != "body" {
			metaData[k] = v
		}
	}

	meta, err := yaml.Marshal(metaData)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to marshal metadata: %w", err)
	}

	title, _ := formData["title"].(string)
	subtitle, _ := formData["subtitle"].(string)

	md, err := MarkdownBody(title, subtitle, body)
	if err != nil {
		return nil, nil, err
	}

	return meta, md, nil
}

// MarkdownBody renders a document body with its title and subtitle headings, escaping any HTML.
func MarkdownBody(title, subtitle, body string) ([]byte, error) {
	tmpl, err := template.New("").Parse("# {{.Title}}\n## {{.Subtitle}}\n\n{{.Body}}")
	if err != nil {
		return nil, fmt.Errorf("failed to parse markdown template: %w", err)
	}

	var buf bytes.Buffer

	err = tmpl.Execute(&buf, struct{ Title, Subtitle, Body string }{title, subtitle, body})
	if err != nil {
		return nil, fmt.Errorf("failed to render markdown: %w", err)
	}

	return buf.Bytes(), nil
}
