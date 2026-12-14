package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestCSRF(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tok := CSRFToken(secret)
	if !ValidCSRF(secret, tok) || ValidCSRF(secret, tok+"x") || ValidCSRF(secret, "") || ValidCSRF([]byte("other"), tok) {
		t.Fatal("csrf validation")
	}
}

func TestSameOrigin(t *testing.T) {
	r := httptest.NewRequest("POST", "/x", nil)
	if !SameOrigin(r, "https://a.ch") {
		t.Fatal("no headers should pass (token still required)")
	}
	r.Header.Set("Origin", "https://evil.example")
	if SameOrigin(r, "https://a.ch") {
		t.Fatal("foreign origin accepted")
	}
	r.Header.Set("Origin", "https://a.ch")
	if !SameOrigin(r, "https://a.ch") {
		t.Fatal("own origin rejected")
	}
	r = httptest.NewRequest("POST", "/x", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	if SameOrigin(r, "https://a.ch") {
		t.Fatal("cross-site accepted")
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "1.2.3.4, 5.6.7.8")
	if ClientIP(r, false) != "10.0.0.1" || ClientIP(r, true) != "5.6.7.8" {
		t.Fatal("client ip")
	}
}
