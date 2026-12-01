package s3blob_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/puppetmaster/topos/internal/store/blob"
	"github.com/puppetmaster/topos/internal/store/blob/s3blob"
)

// Stockage objet de test : TOPO_TEST_S3 (point d'accès, ex. http://127.0.0.1:58333),
// identifiants TOPO_TEST_S3_KEY / TOPO_TEST_S3_SECRET (vides : anonyme).
func TestS3(t *testing.T) {
	ep := os.Getenv("TOPO_TEST_S3")
	if ep == "" {
		t.Skip("TOPO_TEST_S3 absent")
	}
	ctx := context.Background()
	s, err := s3blob.New(ctx, s3blob.Config{Endpoint: ep, Bucket: "topo-test", AccessKey: os.Getenv("TOPO_TEST_S3_KEY"), SecretKey: os.Getenv("TOPO_TEST_S3_SECRET")})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(ctx, "ws/abc", []byte("photo"), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	if b, err := s.Get(ctx, "ws/abc"); err != nil || string(b) != "photo" {
		t.Errorf("relecture : %q %v", b, err)
	}
	if err := s.Delete(ctx, "ws/abc"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get(ctx, "ws/abc"); !errors.Is(err, blob.ErrNotFound) {
		t.Errorf("après suppression : %v", err)
	}
}
