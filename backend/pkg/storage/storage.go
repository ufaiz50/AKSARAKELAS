// Package storage provides local and S3-compatible object storage drivers (S3, Cloudflare R2, MinIO).
package storage

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Driver stores private objects. Keys must be opaque application-generated paths.
type Driver interface {
	Put(context.Context, string, io.Reader, int64, string) error
	Open(context.Context, string) (io.ReadCloser, error)
	Delete(context.Context, string) error
	PresignedGetURL(context.Context, string, time.Duration) (string, error)
}

// ActiveDriverName returns the normalized storage driver name configured in STORAGE_DRIVER.
func ActiveDriverName() string {
	driver := strings.ToLower(strings.TrimSpace(os.Getenv("STORAGE_DRIVER")))
	if driver == "" {
		return "filesystem"
	}
	return driver
}

// NewFromEnv selects filesystem unless STORAGE_DRIVER explicitly selects s3, r2, or minio.
func NewFromEnv() (Driver, error) {
	driver := ActiveDriverName()
	if driver == "filesystem" {
		root := strings.TrimSpace(os.Getenv("UPLOAD_DIR"))
		if root == "" {
			root = "data/uploads"
		}
		return NewFilesystem(root), nil
	}
	if driver != "minio" && driver != "s3" && driver != "r2" {
		return nil, fmt.Errorf("unsupported STORAGE_DRIVER %q", driver)
	}
	return newS3CompatibleFromEnv()
}

// ValidateFromEnv builds the configured storage driver and performs an active readiness probe.
// For s3, r2, or minio, it verifies the bucket exists within a 5-second timeout.
func ValidateFromEnv(ctx context.Context) (Driver, error) {
	drv, err := NewFromEnv()
	if err != nil {
		return nil, err
	}
	switch d := drv.(type) {
	case *filesystem:
		if err := os.MkdirAll(d.root, 0750); err != nil {
			return nil, fmt.Errorf("failed to initialize filesystem storage root %q: %w", d.root, err)
		}
		return d, nil
	case *minioDriver:
		if ctx == nil {
			ctx = context.Background()
		}
		probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		exists, err := d.client.BucketExists(probeCtx, d.bucket)
		if err != nil {
			return nil, fmt.Errorf("object storage readiness check failed for bucket %q: %w", d.bucket, err)
		}
		if !exists {
			return nil, fmt.Errorf("object storage bucket %q does not exist", d.bucket)
		}
		return d, nil
	default:
		return drv, nil
	}
}

// MustNewFromEnv validates storage from environment and terminates the process on error.
func MustNewFromEnv(ctx context.Context) Driver {
	drv, err := ValidateFromEnv(ctx)
	if err != nil {
		log.Fatalf("fatal storage initialization error: %v", err)
	}
	return drv
}

type filesystem struct{ root string }

func NewFilesystem(root string) Driver { return &filesystem{root: root} }

func (d *filesystem) fullPath(key string) (string, error) {
	if strings.ContainsRune(key, '\x00') || strings.Contains(key, "\\") {
		return "", fmt.Errorf("invalid object key")
	}
	cleaned := filepath.Clean(key)
	if cleaned == "." || filepath.IsAbs(cleaned) || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("invalid object key")
	}
	full := filepath.Join(d.root, cleaned)
	absRoot, err1 := filepath.Abs(d.root)
	absFull, err2 := filepath.Abs(full)
	if err1 == nil && err2 == nil {
		rel, relErr := filepath.Rel(absRoot, absFull)
		if relErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return "", fmt.Errorf("invalid object key")
		}
	}
	return full, nil
}

func (d *filesystem) Put(_ context.Context, key string, body io.Reader, _ int64, _ string) error {
	path, err := d.fullPath(key)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0640)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(f, body)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(path)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(path)
		return closeErr
	}
	return nil
}

func (d *filesystem) Open(_ context.Context, key string) (io.ReadCloser, error) {
	path, err := d.fullPath(key)
	if err != nil {
		return nil, err
	}
	return os.Open(path)
}

func (d *filesystem) Delete(_ context.Context, key string) error {
	path, err := d.fullPath(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (d *filesystem) PresignedGetURL(_ context.Context, _ string, _ time.Duration) (string, error) {
	return "", fmt.Errorf("filesystem driver has no presigned URL")
}

type minioDriver struct {
	client, publicClient *minio.Client
	bucket               string
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func newS3CompatibleFromEnv() (Driver, error) {
	endpoint := firstEnv("S3_ENDPOINT", "MINIO_ENDPOINT")
	bucket := firstEnv("S3_BUCKET", "MINIO_BUCKET")
	accessKey := firstEnv("S3_ACCESS_KEY", "MINIO_ACCESS_KEY")
	secretKey := firstEnv("S3_SECRET_KEY", "MINIO_SECRET_KEY")
	region := firstEnv("S3_REGION", "MINIO_REGION")
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return nil, fmt.Errorf("S3_ENDPOINT/MINIO_ENDPOINT, S3_BUCKET/MINIO_BUCKET, S3_ACCESS_KEY/MINIO_ACCESS_KEY, and S3_SECRET_KEY/MINIO_SECRET_KEY are required")
	}

	useSSLStr := firstEnv("S3_USE_SSL", "MINIO_USE_SSL")
	secure := strings.EqualFold(useSSLStr, "true") || strings.HasPrefix(strings.ToLower(endpoint), "https://")
	if strings.HasPrefix(strings.ToLower(endpoint), "http://") && useSSLStr == "" {
		secure = false
	}

	makeClient := func(rawEndpoint string, isSecure bool) (*minio.Client, error) {
		trimmed := strings.TrimPrefix(strings.TrimPrefix(rawEndpoint, "https://"), "http://")
		return minio.New(trimmed, &minio.Options{
			Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
			Secure: isSecure,
			Region: region,
		})
	}

	client, err := makeClient(endpoint, secure)
	if err != nil {
		return nil, err
	}
	publicClient := client
	if publicEndpoint := firstEnv("S3_PUBLIC_ENDPOINT", "MINIO_PUBLIC_ENDPOINT"); publicEndpoint != "" {
		pubSecure := secure
		if strings.HasPrefix(strings.ToLower(publicEndpoint), "https://") {
			pubSecure = true
		} else if strings.HasPrefix(strings.ToLower(publicEndpoint), "http://") {
			pubSecure = false
		}
		publicClient, err = makeClient(publicEndpoint, pubSecure)
		if err != nil {
			return nil, err
		}
	}
	return &minioDriver{client: client, publicClient: publicClient, bucket: bucket}, nil
}

func (d *minioDriver) Put(ctx context.Context, key string, body io.Reader, size int64, contentType string) error {
	_, err := d.client.PutObject(ctx, d.bucket, key, body, size, minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (d *minioDriver) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	object, err := d.client.GetObject(ctx, d.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err = object.Stat(); err != nil {
		_ = object.Close()
		return nil, err
	}
	return object, nil
}

func (d *minioDriver) Delete(ctx context.Context, key string) error {
	return d.client.RemoveObject(ctx, d.bucket, key, minio.RemoveObjectOptions{})
}

func (d *minioDriver) PresignedGetURL(ctx context.Context, key string, expiry time.Duration) (string, error) {
	u, err := d.publicClient.PresignedGetObject(ctx, d.bucket, key, expiry, nil)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}
