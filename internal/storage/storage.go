package storage

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log"
	"os"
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

// Storage provides storage operations with support for S3 and local filesystem.
type Storage struct {
	UseS3      bool
	BucketName string
	BaseDir    string // Directory for local storage, defaults to "storage"
	S3Client   *s3.Client
}

// NewStorage initializes a new Storage instance.
func NewStorage(ctx context.Context) (*Storage, error) {
	// The USE_S3 environment variable determines whether to use S3 or local storage.
	useS3 := os.Getenv("USE_S3") == "true"
	bucketName := os.Getenv("AWS_BUCKET_NAME")
	region := os.Getenv("AWS_REGION")

	if useS3 {
		if bucketName == "" || region == "" {
			return nil, errors.New("AWS_BUCKET_NAME or AWS_REGION is not set in the environment variables")
		}

		cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
		if err != nil {
			return nil, fmt.Errorf("unable to load SDK config, %w", err)
		}

		client := s3.NewFromConfig(cfg)

		return &Storage{
			UseS3:      true,
			BucketName: bucketName,
			BaseDir:    "storage",
			S3Client:   client,
		}, nil
	}

	// Find project root by looking for go.mod
	projectRoot, err := findProjectRoot()
	if err != nil {
		return nil, fmt.Errorf("failed to find project root: %w", err)
	}

	baseDir := filepath.Join(projectRoot, "storage")

	// Verify storage directory exists
	_, err = os.Stat(baseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("storage directory not found at %s", baseDir)
		}

		return nil, fmt.Errorf("failed to check storage directory: %w", err)
	}

	return &Storage{
		UseS3:      false,
		BucketName: "",
		BaseDir:    baseDir,
		S3Client:   nil,
	}, nil
}

// ListObjects lists the objects in the storage.
func (s *Storage) ListObjects(ctx context.Context, prefix string) ([]types.Object, error) {
	if s.UseS3 {
		return s.listS3Objects(ctx, prefix)
	}

	return s.listLocalObjects(prefix)
}

func (s *Storage) listS3Objects(ctx context.Context, prefix string) ([]types.Object, error) {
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

// listLocalObjects lists objects previously pulled from S3 or stored manually.
// This doesn't recursively retrieve directories, only the files from the passed in directory.
// Subdirectories are ignored.
func (s *Storage) listLocalObjects(prefix string) ([]types.Object, error) {
	fullPath, err := LocalPath(s.BaseDir, prefix)
	if err != nil {
		return nil, fmt.Errorf("getting local path: %w", err)
	}

	_, err = os.Stat(fullPath)
	if os.IsNotExist(err) {
		err = os.MkdirAll(fullPath, 0750)
		if err != nil {
			return nil, fmt.Errorf("creating local storage directory: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("checking local storage directory: %w", err)
	}

	entries, err := os.ReadDir(fullPath)
	if err != nil {
		return nil, fmt.Errorf("reading local storage directory: %w", err)
	}

	objects := make([]types.Object, 0, len(entries))
	for _, entry := range entries {
		// Use IsDir() to filter out directories
		if entry.IsDir() {
			continue
		}

		// File info for size and mod time
		fileInfo, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("getting file info: %w", err)
		}

		keyPath, err := LocalPath(prefix, entry.Name())
		if err != nil {
			return nil, fmt.Errorf("getting local path: %w", err)
		}

		objects = append(objects, types.Object{
			Key:          aws.String(keyPath),
			LastModified: aws.Time(fileInfo.ModTime()),
			Size:         aws.Int64(fileInfo.Size()),
		})
	}

	// Sort by date desc
	sort.Slice(objects, func(i, j int) bool {
		return objects[i].LastModified.After(*objects[j].LastModified)
	})

	return objects, nil
}

// getS3Object streams an object's body straight from S3.
func (s *Storage) getS3Object(ctx context.Context, key string) (io.ReadCloser, error) {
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

// closeLogged closes c and logs any error, for use in defer.
func closeLogged(c io.Closer, key string) {
	err := c.Close()
	if err != nil {
		log.Printf("failed to close %s: %v", key, err)
	}
}

func (s *Storage) UploadFileToS3(ctx context.Context, objectKey string) error {
	if !s.UseS3 {
		return errors.New("storage is configured to be local, not configured to use S3")
	}

	fileName, err := LocalPath(s.BaseDir, objectKey)
	if err != nil {
		return fmt.Errorf("getting local path: %w", err)
	}

	// #nosec G304 -- fileName is validated by LocalPath to prevent path traversal
	file, err := os.Open(fileName)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	_, err = s.S3Client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.BucketName),
		Key:    aws.String(objectKey),
		Body:   file,
	})
	if err != nil {
		return fmt.Errorf("failed to upload to S3: %w", err)
	}

	return nil
}

// GetPreparedFile retrieves a file and decodes it.
func (s *Storage) GetPreparedFile(ctx context.Context, key string, document any) error {
	file, err := s.GetFile(ctx, key)
	if err != nil {
		return err
	}
	defer closeLogged(file, key)

	err = DecodeFile(file, document)
	if err != nil {
		return fmt.Errorf("failed to decode %s: %w", key, err)
	}

	return nil
}

// GetFile opens key for reading, from S3 or the local directory, without touching disk in S3 mode.
func (s *Storage) GetFile(ctx context.Context, key string) (io.ReadCloser, error) {
	localPath, err := LocalPath(s.BaseDir, key)
	if err != nil {
		return nil, fmt.Errorf("getting local path: %w", err)
	}

	if s.UseS3 {
		return s.getS3Object(ctx, key)
	}

	info, err := os.Stat(localPath)
	if os.IsNotExist(err) || (err == nil && info.IsDir()) {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, key)
	}

	// #nosec G304 -- localPath is validated by LocalPath to prevent path traversal
	file, err := os.Open(localPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}

	return file, nil
}

// GetImage returns the URL path an image is served from.
func (s *Storage) GetImage(imageName string) (string, error) {
	if !filepath.IsLocal(imageName) {
		return "", fmt.Errorf("invalid filepath: %s", imageName)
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

func (s *Storage) checkStorage() string {
	if s.UseS3 {
		_, err := s.S3Client.HeadBucket(context.Background(), &s3.HeadBucketInput{
			Bucket: aws.String(s.BucketName),
		})
		if err != nil {
			log.Printf("health: S3 connection down: %v", err)

			return fmt.Sprintf("error: %v", err)
		}

		return "ok"
	}

	_, err := os.Stat(s.BaseDir)
	if os.IsNotExist(err) {
		return "error: local storage directory missing"
	}

	return "ok"
}

// findProjectRoot walks up the directory tree to find the project root based on go.mod.
func findProjectRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("failed to get current working directory: %w", err)
	}

	dir := cwd
	for {
		// Check if go.mod exists in current directory
		goModPath := filepath.Join(dir, "go.mod")

		_, err := os.Stat(goModPath)
		if err == nil {
			return dir, nil
		}

		// Move up one directory
		parent := filepath.Dir(dir)
		if parent == dir {
			// Reached root without finding go.mod
			return "", errors.New("could not find project root (go.mod)")
		}

		dir = parent
	}
}

// LocalPath checks validity and security of filename, returning the full local path.
func LocalPath(path, filename string) (string, error) {
	fp := filepath.Join(path, filename)
	cleaned := filepath.Clean(fp)

	// IsLocal ensures filename is within the subtree, not absolute, and not empty.
	if !filepath.IsLocal(filename) {
		return "", fmt.Errorf("invalid filepath: %s", filename)
	}

	return cleaned, nil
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
	defer closeLogged(file, mdKey)

	content, err := io.ReadAll(file)
	if err != nil {
		return "", fmt.Errorf("failed to read body: %w", err)
	}

	return string(content), nil
}

// WriteFile stores raw bytes at key, writing locally and, in S3 mode, uploading
// as well. The local copy is written either way because that directory doubles
// as the read cache — skipping it would leave the new file invisible until
// something else pulled it down.
func (s *Storage) WriteFile(ctx context.Context, key string, content []byte) error {
	path, err := LocalPath(s.BaseDir, key)
	if err != nil {
		return fmt.Errorf("getting local path: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), 0750)
	if err != nil {
		return fmt.Errorf("failed to create directory for %s: %w", key, err)
	}

	err = os.WriteFile(path, content, 0600)
	if err != nil {
		return fmt.Errorf("failed to write %s: %w", key, err)
	}

	if !s.UseS3 {
		return nil
	}

	err = s.UploadFileToS3(ctx, key)
	if err != nil {
		return fmt.Errorf("failed to upload %s: %w", key, err)
	}

	return nil
}

// DeleteDocument removes both halves of a document — the .yaml metadata and the
// .md body — in whichever storage mode is active. In S3 mode the local cache
// copies are removed too, otherwise the deleted document keeps being served from
// disk.
//
// A missing file is not an error: the goal is that the document is gone, and a
// half-written document must still be removable.
func (s *Storage) DeleteDocument(ctx context.Context, yamlKey string) error {
	mdKey := strings.TrimSuffix(yamlKey, ".yaml") + ".md"

	for _, key := range []string{yamlKey, mdKey} {
		if s.UseS3 {
			err := s.deleteS3Object(ctx, key)
			if err != nil {
				return err
			}
		}

		err := s.deleteLocalFile(key)
		if err != nil {
			return err
		}
	}

	return nil
}

func (s *Storage) deleteS3Object(ctx context.Context, key string) error {
	_, err := s.S3Client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.BucketName),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("failed to delete %s from S3: %w", key, err)
	}

	return nil
}

func (s *Storage) deleteLocalFile(key string) error {
	path, err := LocalPath(s.BaseDir, key)
	if err != nil {
		return fmt.Errorf("getting local path: %w", err)
	}

	err = os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to delete %s: %w", key, err)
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
	defer closeLogged(file, mdKey)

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

// WriteMarkdownDocument writes a document as two separate files:
// - yamlPath: YAML metadata file containing title, subtitle, tags, author, etc.
// - mdPath: Markdown body file containing the document content.
// The "body" key in formData is written to mdPath; all other keys are written as YAML to yamlPath.
func WriteMarkdownDocument(yamlPath, mdPath string, formData map[string]any) error {
	err := os.MkdirAll(filepath.Dir(yamlPath), 0750)
	if err != nil {
		return fmt.Errorf("failed to create directories for %s: %w", yamlPath, err)
	}

	var body string

	if bodyVal, exists := formData["body"]; exists {
		var ok bool

		body, ok = bodyVal.(string)
		if !ok {
			return fmt.Errorf("WriteMarkdownDocument: body must be a string, got %T", bodyVal)
		}
	}

	metaData := make(map[string]any, len(formData))
	for k, v := range formData {
		if k != "body" {
			metaData[k] = v
		}
	}

	fm, err := yaml.Marshal(metaData)
	if err != nil {
		return fmt.Errorf("failed to marshal metadata: %w", err)
	}

	// #nosec G304 -- yamlPath comes from internal code paths, validated by callers using LocalPath
	yf, err := os.Create(yamlPath)
	if err != nil {
		return fmt.Errorf("failed to create yaml file: %w", err)
	}
	defer yf.Close()

	_, err = yf.Write(fm)
	if err != nil {
		return fmt.Errorf("failed to write yaml file: %w", err)
	}

	// #nosec G304 -- mdPath comes from internal code paths, validated by callers using LocalPath
	mf, err := os.Create(mdPath)
	if err != nil {
		return fmt.Errorf("failed to create markdown file: %w", err)
	}
	defer mf.Close()

	title, _ := formData["title"].(string)
	subtitle, _ := formData["subtitle"].(string)

	tmpl, err := template.New("").Parse("# {{.Title}}\n## {{.Subtitle}}\n\n{{.Body}}")
	if err != nil {
		return fmt.Errorf("failed to parse markdown template: %w", err)
	}

	err = tmpl.Execute(mf, struct{ Title, Subtitle, Body string }{title, subtitle, body})
	if err != nil {
		return fmt.Errorf("failed to write markdown file: %w", err)
	}

	return nil
}
