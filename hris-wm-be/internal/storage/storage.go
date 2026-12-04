package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Store struct {
	client *minio.Client
	bucket string
	prefix string
	ttl    time.Duration
}

func NewFromEnv() (*Store, error) {
	endpoint := strings.TrimSpace(os.Getenv("MINIO_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("MINIO_BUCKET"))
	access := os.Getenv("MINIO_ACCESS_KEY")
	secret := os.Getenv("MINIO_SECRET_KEY")
	if endpoint == "" || bucket == "" || access == "" || secret == "" {
		return nil, nil // Storage is optional for local development.
	}
	useSSL, _ := strconv.ParseBool(os.Getenv("MINIO_USE_SSL"))
	client, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(access, secret, ""), Secure: useSSL})
	if err != nil {
		return nil, fmt.Errorf("init object storage: %w", err)
	}
	ttl := 15 * time.Minute
	if raw := strings.TrimSpace(os.Getenv("MINIO_PRESIGN_TTL")); raw != "" {
		if parsed, err := time.ParseDuration(raw); err == nil && parsed > 0 {
			ttl = parsed
		}
	}
	return &Store{client: client, bucket: bucket, prefix: strings.Trim(os.Getenv("MINIO_OBJECT_PREFIX"), "/"), ttl: ttl}, nil
}

func (s *Store) Put(ctx context.Context, objectName, contentType string, size int64, reader io.Reader) (string, error) {
	if s == nil {
		return "", fmt.Errorf("object storage belum dikonfigurasi")
	}
	key := filepath.ToSlash(strings.Trim(strings.Join([]string{s.prefix, objectName}, "/"), "/"))
	_, err := s.client.PutObject(ctx, s.bucket, key, reader, size, minio.PutObjectOptions{ContentType: contentType})
	if err != nil {
		return "", fmt.Errorf("upload evidence: %w", err)
	}
	return key, nil
}

func (s *Store) URL(ctx context.Context, key string) (string, error) {
	if s == nil {
		return "", fmt.Errorf("object storage belum dikonfigurasi")
	}
	url, err := s.client.PresignedGetObject(ctx, s.bucket, key, s.ttl, nil)
	if err != nil {
		return "", fmt.Errorf("create evidence url: %w", err)
	}
	return url.String(), nil
}

func (s *Store) Remove(ctx context.Context, key string) error {
	if s == nil {
		return fmt.Errorf("object storage belum dikonfigurasi")
	}
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

func (s *Store) Open(ctx context.Context, key string) (*minio.Object, error) {
	if s == nil {
		return nil, fmt.Errorf("object storage belum dikonfigurasi")
	}
	return s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
}
