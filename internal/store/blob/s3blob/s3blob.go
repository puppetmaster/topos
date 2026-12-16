// Package s3blob : blob.Store sur un stockage objet compatible S3 (SeaweedFS,
// Garage, MinIO…) par minio-go. Réservé au service hébergé (cmd/croquis-host).
package s3blob

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/puppetmaster/topos/internal/store/blob"
)

// Config : point d'accès (« http://127.0.0.1:8333 »), seau, identifiants (vides : anonyme).
type Config struct {
	Endpoint  string
	Bucket    string
	AccessKey string
	SecretKey string
	Region    string
}

// S3 : un seau.
type S3 struct {
	c      *minio.Client
	bucket string
}

// New se connecte et crée le seau au besoin.
func New(ctx context.Context, cfg Config) (*S3, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Host == "" {
		return nil, errors.New("s3 : point d'accès invalide (http(s)://hôte:port)")
	}
	var cr *credentials.Credentials
	if cfg.AccessKey != "" {
		cr = credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, "")
	} else {
		cr = credentials.New(&credentials.Static{})
	}
	c, err := minio.New(u.Host, &minio.Options{Creds: cr, Secure: u.Scheme == "https", Region: cfg.Region})
	if err != nil {
		return nil, err
	}
	ok, err := c.BucketExists(ctx, cfg.Bucket)
	if err != nil {
		return nil, err
	}
	if !ok {
		if err := c.MakeBucket(ctx, cfg.Bucket, minio.MakeBucketOptions{Region: cfg.Region}); err != nil {
			return nil, err
		}
	}
	return &S3{c: c, bucket: cfg.Bucket}, nil
}

func (s *S3) Put(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := s.c.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (s *S3) Get(ctx context.Context, key string) ([]byte, error) {
	o, err := s.c.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer func() { _ = o.Close() }()
	b, err := io.ReadAll(o)
	if err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, blob.ErrNotFound
		}
		return nil, err
	}
	return b, nil
}

func (s *S3) Open(ctx context.Context, key string) (blob.ReadSeekCloser, int64, error) {
	o, err := s.c.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, 0, err
	}
	info, err := o.Stat()
	if err != nil {
		_ = o.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return nil, 0, blob.ErrNotFound
		}
		return nil, 0, err
	}
	return o, info.Size, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	return s.c.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

var _ blob.Store = (*S3)(nil)
