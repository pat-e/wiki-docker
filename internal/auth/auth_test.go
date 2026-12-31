package auth

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pat-e/wiki-docker/internal/config"
)

func TestHashAndVerifyPassword(t *testing.T) {
	const password = "correct horse battery staple"

	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if hash == password {
		t.Fatal("hash must not equal the plaintext password")
	}
	if !VerifyPassword(hash, password) {
		t.Error("correct password was rejected")
	}
	for _, wrong := range []string{"", "Correct horse battery staple", password + " "} {
		if VerifyPassword(hash, wrong) {
			t.Errorf("wrong password %q was accepted", wrong)
		}
	}

	second, err := HashPassword(password)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if second == hash {
		t.Error("hashes of the same password must be salted and differ")
	}
}

func TestVerifyPasswordInvalidHash(t *testing.T) {
	for _, hash := range []string{"", "plaintext", "$2a$10$truncated"} {
		if VerifyPassword(hash, "plaintext") {
			t.Errorf("invalid hash %q verified", hash)
		}
	}
}

func TestHashPasswordTooLong(t *testing.T) {
	// bcrypt only considers 72 bytes; longer input must fail, not be truncated.
	if _, err := HashPassword(strings.Repeat("x", 73)); err == nil {
		t.Error("expected an error for a password longer than 72 bytes")
	}
}

func TestGenerateToken(t *testing.T) {
	raw, hash, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		t.Fatalf("token is not URL-safe base64: %v", err)
	}
	if len(decoded) != 32 {
		t.Errorf("token entropy = %d bytes, want 32", len(decoded))
	}
	if hash != HashToken(raw) {
		t.Errorf("returned hash %q does not match HashToken(raw)", hash)
	}

	other, _, err := GenerateToken()
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	if other == raw {
		t.Error("two generated tokens are identical")
	}
}

func TestHashToken(t *testing.T) {
	// SHA-256 test vector for "abc".
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := HashToken("abc"); got != want {
		t.Errorf("HashToken(abc) = %q, want %q", got, want)
	}
}

func TestIsSecureRequest(t *testing.T) {
	tests := []struct {
		name    string
		mode    string
		trusted bool
		tls     bool
		proto   string
		want    bool
	}{
		{name: "auto plain http", mode: "auto", trusted: true, want: false},
		{name: "auto direct tls", mode: "auto", tls: true, want: true},
		{name: "auto forwarded https", mode: "auto", trusted: true, proto: "https", want: true},
		{name: "auto forwarded https mixed case", mode: "auto", trusted: true, proto: "HTTPS", want: true},
		{name: "auto forwarded http", mode: "auto", trusted: true, proto: "http", want: false},
		{name: "auto untrusted proxy", mode: "auto", trusted: false, proto: "https", want: false},
		{name: "empty mode behaves as auto", mode: "", trusted: true, proto: "https", want: true},
		{name: "true over plain http", mode: "true", want: true},
		{name: "1 over plain http", mode: "1", want: true},
		{name: "yes over plain http", mode: "yes", want: true},
		{name: "false over tls", mode: "false", tls: true, want: false},
		{name: "false ignores forwarded https", mode: "false", trusted: true, proto: "https", want: false},
		{name: "0 over tls", mode: "0", tls: true, want: false},
		{name: "no over tls", mode: "no", tls: true, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://wiki.example/", nil)
			if tt.tls {
				r.TLS = &tls.ConnectionState{}
			}
			if tt.proto != "" {
				r.Header.Set("X-Forwarded-Proto", tt.proto)
			}
			cfg := config.Config{SecureCookies: tt.mode, TrustedProxies: tt.trusted}
			if got := isSecureRequest(r, cfg); got != tt.want {
				t.Errorf("isSecureRequest = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "http://wiki.example/", nil)
	cfg := config.Config{SecureCookies: "true"}

	set := httptest.NewRecorder()
	SetSessionCookie(set, r, cfg, "token-value", time.Now().Add(time.Hour))
	cleared := httptest.NewRecorder()
	ClearSessionCookie(cleared, r, cfg)

	for name, rec := range map[string]*httptest.ResponseRecorder{"set": set, "clear": cleared} {
		cookies := rec.Result().Cookies()
		if len(cookies) != 1 {
			t.Fatalf("%s: got %d cookies, want 1", name, len(cookies))
		}
		c := cookies[0]
		if c.Name != SessionCookieName || c.Path != "/" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			t.Errorf("%s: unexpected cookie attributes: %+v", name, c)
		}
	}
	if got := set.Result().Cookies()[0].Value; got != "token-value" {
		t.Errorf("set cookie value = %q", got)
	}
	if c := cleared.Result().Cookies()[0]; c.Value != "" || c.MaxAge >= 0 {
		t.Errorf("clear cookie must be empty and expired: %+v", c)
	}
}

func TestUserFromContextEmpty(t *testing.T) {
	if u := UserFromContext(context.Background()); u != nil {
		t.Errorf("expected nil user, got %+v", u)
	}
}
