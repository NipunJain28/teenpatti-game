package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiskPutKeyDelete(t *testing.T) {
	dir := t.TempDir()

	s, err := New(Config{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}

	url, err := s.Put(context.Background(), "avatars/u1/a.webp", "image/webp", []byte("img"))
	if err != nil || url != "/media/avatars/u1/a.webp" {
		t.Fatalf("put: %q %v", url, err)
	}

	if b, _ := os.ReadFile(filepath.Join(dir, "avatars/u1/a.webp")); string(b) != "img" {
		t.Fatalf("file has %q", b)
	}

	if k := s.Key(url); k != "avatars/u1/a.webp" {
		t.Fatalf("key %q", k)
	}

	if k := s.Key("https://elsewhere.example/x.png"); k != "" {
		t.Fatalf("foreign link gave key %q", k)
	}

	if err := s.Delete(context.Background(), "avatars/u1/a.webp"); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(dir, "avatars/u1/a.webp")); !os.IsNotExist(err) {
		t.Fatal("file still there")
	}
}

func TestDiskRejectsEscapingKeys(t *testing.T) {
	s, _ := New(Config{Dir: t.TempDir()})

	if _, err := s.Put(context.Background(), "../outside.txt", "text/plain", []byte("x")); err == nil {
		t.Fatal("a key outside the folder was accepted")
	}
}

func TestBucketNeedsEndpoint(t *testing.T) {
	if _, err := New(Config{Bucket: "b"}); err == nil {
		t.Fatal("bucket without endpoint was accepted")
	}
}

func TestDiskServesFilesNotFolders(t *testing.T) {
	dir := t.TempDir()
	s, _ := New(Config{Dir: dir})
	_, _ = s.Put(context.Background(), "voice/r1/a.webm", "audio/webm", []byte("clip"))

	h := s.(*Disk).Serve("/media/")(http.NotFoundHandler())

	for path, want := range map[string]int{"/media/voice/r1/a.webm": 200, "/media/voice/r1": 404, "/media/../x": 404} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))

		if rec.Code != want {
			t.Errorf("%s: got %d, want %d", path, rec.Code, want)
		}
	}
}

func TestPrivateBucketRedirectsToSignedLink(t *testing.T) {
	s, err := New(Config{Bucket: "tp-media", Endpoint: "s3.eu-central-003.backblazeb2.com", Region: "eu-central-003", AccessKey: "k", SecretKey: "s"})
	if err != nil {
		t.Fatal(err)
	}

	b := s.(*S3)
	if !b.Private() || b.Key("/media/voice/r/a.webm") != "voice/r/a.webm" {
		t.Fatalf("private=%v key=%q", b.Private(), b.Key("/media/voice/r/a.webm"))
	}

	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	srv := b.Serve("/media/")(next)

	for path, want := range map[string]int{
		"/media/voice/r/a.webm": http.StatusFound,
		"/media/":               http.StatusNotFound,
		"/media/../x":           http.StatusNotFound,
		"/api/me":               http.StatusTeapot,
	} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		if rec.Code != want {
			t.Fatalf("%s: got %d, want %d", path, rec.Code, want)
		}

		loc := rec.Header().Get("Location")
		if want == http.StatusFound && (!strings.HasPrefix(loc, "https://s3.eu-central-003.backblazeb2.com/tp-media/voice/r/a.webm?") ||
			!strings.Contains(loc, "X-Amz-Signature=") || rec.Header().Get("Cache-Control") != redirectCache) {
			t.Fatalf("redirect %q cache %q", loc, rec.Header().Get("Cache-Control"))
		}
	}
}
