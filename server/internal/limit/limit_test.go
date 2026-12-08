package limit

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestAllowResetsEachWindow(t *testing.T) {
	l := New(2, time.Minute)
	now := time.Now()

	if !l.Allow("a", now) || !l.Allow("a", now) {
		t.Fatal("first two hits should pass")
	}

	if l.Allow("a", now) {
		t.Fatal("third hit in the window should fail")
	}

	if !l.Allow("b", now) {
		t.Fatal("other keys have their own budget")
	}

	if !l.Allow("a", now.Add(time.Minute)) {
		t.Fatal("a new window starts fresh")
	}
}

func TestClientIPTrustsProxyOnlyWhenTold(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5000"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 1.2.3.4")

	if got := ClientIP(r, "", false); got != "10.0.0.1" {
		t.Fatalf("without a proxy got %s", got)
	}

	if got := ClientIP(r, "", true); got != "1.2.3.4" {
		t.Fatalf("behind a proxy got %s", got)
	}

	r.Header.Set("CF-Connecting-IP", "5.6.7.8")
	if got := ClientIP(r, "CF-Connecting-IP", true); got != "5.6.7.8" {
		t.Fatalf("with an edge header got %s", got)
	}
}
