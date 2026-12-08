// Package media stores user files (avatars, voice notes) outside the database and returns public links.
package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Store keeps a file under key and returns the link clients load it from.
type Store interface {
	Put(ctx context.Context, key, contentType string, data []byte) (string, error)
	Delete(ctx context.Context, key string) error
	// Key turns a link this store returned back into its key, or "" if it isn't ours.
	Key(url string) string
}

// Files never change once written (new uploads get new keys), so clients may cache them for a year.
const cacheForever = "public, max-age=31536000, immutable"

// Config picks the backend: S3/R2 when a bucket is set, else a local folder.
type Config struct {
	Endpoint, Region, Bucket, AccessKey, SecretKey string
	PublicURL                                      string // where clients read files; empty with a bucket means a private bucket served via /media
	Dir                                            string // local folder when no bucket is set
}

func New(c Config) (Store, error) {
	if c.Bucket == "" {
		if c.PublicURL == "" {
			c.PublicURL = "/media"
		}

		return &Disk{dir: c.Dir, base: strings.TrimRight(c.PublicURL, "/")}, os.MkdirAll(c.Dir, 0o755)
	}

	if c.Endpoint == "" {
		return nil, errors.New("MEDIA_ENDPOINT is required with MEDIA_BUCKET")
	}

	private := c.PublicURL == ""
	if private {
		c.PublicURL = "/media"
	}

	cl, err := minio.New(c.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
		Secure: true,
		Region: c.Region,
	})
	if err != nil {
		return nil, err
	}

	return &S3{cl: cl, bucket: c.Bucket, base: strings.TrimRight(c.PublicURL, "/"), private: private}, nil
}

// S3 talks to any S3-compatible bucket; in production that's Cloudflare R2 behind its CDN.
type S3 struct {
	cl      *minio.Client
	bucket  string
	base    string
	private bool
}

// Private reports whether clients must be sent through Serve rather than to the bucket directly.
func (s *S3) Private() bool { return s.private }

// A signed link lives 7 days (the S3 maximum); browsers may reuse the redirect to it for 1 day.
const (
	signedFor     = 7 * 24 * time.Hour
	redirectCache = "private, max-age=86400"
)

// Serve redirects GETs under prefix to a short-lived signed link, so a private bucket still streams files directly.
func (s *S3) Serve(prefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key, ok := strings.CutPrefix(r.URL.Path, prefix)
			if !ok || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
				next.ServeHTTP(w, r)
				return
			}

			if key == "" || strings.Contains(key, "..") || strings.HasSuffix(key, "/") {
				http.NotFound(w, r)
				return
			}

			u, err := s.cl.PresignedGetObject(r.Context(), s.bucket, key, signedFor, url.Values{})
			if err != nil {
				http.Error(w, "media unavailable", http.StatusBadGateway)
				return
			}

			w.Header().Set("Cache-Control", redirectCache)
			http.Redirect(w, r, u.String(), http.StatusFound)
		})
	}
}

func (s *S3) Put(ctx context.Context, key, contentType string, data []byte) (string, error) {
	_, err := s.cl.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType, CacheControl: cacheForever})
	if err != nil {
		return "", fmt.Errorf("upload %s: %w", key, err)
	}

	return s.base + "/" + key, nil
}

func (s *S3) Delete(ctx context.Context, key string) error {
	return s.cl.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

func (s *S3) Key(url string) string { return keyOf(s.base, url) }

// Disk writes files to a local folder, served by the app at /media; for development and single-box hosting.
type Disk struct {
	dir  string
	base string
}

func (d *Disk) Put(_ context.Context, key, _ string, data []byte) (string, error) {
	p, err := d.path(key)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}

	// Write then rename, so a reader never sees half a file.
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return "", err
	}

	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}

	return d.base + "/" + key, nil
}

func (d *Disk) Delete(_ context.Context, key string) error {
	p, err := d.path(key)
	if err != nil {
		return err
	}

	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

func (d *Disk) Key(url string) string { return keyOf(d.base, url) }

// Serve answers GETs under prefix from the folder, ahead of the app's routes; folders are never listed.
func (d *Disk) Serve(prefix string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key, ok := strings.CutPrefix(r.URL.Path, prefix)
			if !ok || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
				next.ServeHTTP(w, r)
				return
			}

			p, err := d.path(key)
			if fi, statErr := os.Stat(p); err != nil || statErr != nil || fi.IsDir() {
				http.NotFound(w, r)
				return
			}

			http.ServeFile(w, r, p)
		})
	}
}

func (d *Disk) path(key string) (string, error) {
	clean := filepath.Clean("/" + key)
	if clean == "/" || strings.Contains(key, "..") {
		return "", errors.New("bad media key")
	}

	return filepath.Join(d.dir, clean), nil
}

func keyOf(base, url string) string {
	if k, ok := strings.CutPrefix(url, base+"/"); ok {
		return k
	}

	return ""
}
