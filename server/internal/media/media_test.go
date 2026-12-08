package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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

func TestBucketNeedsEndpointAndLink(t *testing.T) {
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
