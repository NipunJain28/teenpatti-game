package handler

import (
	"testing"
	"time"
)

// Expected value computed independently: printf '1700000000:u1' | openssl dgst -sha1 -hmac s3cret -binary | base64
func TestTurnCredentialMatchesCoturn(t *testing.T) {
	name, cred := TurnCredential("s3cret", "u1", time.Unix(1700000000, 0))

	if name != "1700000000:u1" {
		t.Fatalf("username %q", name)
	}

	if cred != "4UcptkFZVgURM7k6kAX3uCsw7gE=" {
		t.Fatalf("credential %q, want %q", cred, "4UcptkFZVgURM7k6kAX3uCsw7gE=")
	}
}
