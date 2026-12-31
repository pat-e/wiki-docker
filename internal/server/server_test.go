package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pat-e/wiki-docker/internal/config"
)

func TestNewDoesNotPanic(t *testing.T) {
	handler := New(nil, config.Config{})
	if handler == nil {
		t.Fatal("expected non-nil http.Handler")
	}
}

func TestCollabSocketRequiresSignIn(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/ws/pages/00000000-0000-0000-0000-000000000000", nil)
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	r.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	w := httptest.NewRecorder()
	New(nil, config.Config{}).ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", w.Code)
	}
}
