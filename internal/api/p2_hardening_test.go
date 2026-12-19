package api

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"homolog/internal/config"
)

func TestP2_GateHandlerAttemptsCleanup(t *testing.T) {
	cfg := &config.Config{
		GatePasscode: "SECRET-TEST-2026",
		JWTSecret:    "test-secret-key-at-least-32-bytes-long",
	}
	h := NewGateHandler(cfg)

	// Pré-remplir une entrée expirée (> 15 min) et une entrée récente
	h.mu.Lock()
	h.attempts["198.51.100.1"] = &gateAttempt{count: 3, firstFail: time.Now().Add(-20 * time.Minute)}
	h.attempts["198.51.100.2"] = &gateAttempt{count: 2, firstFail: time.Now().Add(-1 * time.Minute)}
	h.lastCleanup = time.Now().Add(-20 * time.Minute)
	h.mu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/gate/unlock", bytes.NewBufferString(`{"passcode":"WRONG"}`))
	req.RemoteAddr = "198.51.100.3:12345"
	rr := httptest.NewRecorder()
	h.Unlock(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong passcode, got %d", rr.Code)
	}

	h.mu.Lock()
	_, expiredStillPresent := h.attempts["198.51.100.1"]
	_, recentStillPresent := h.attempts["198.51.100.2"]
	h.mu.Unlock()

	if expiredStillPresent {
		t.Fatal("expected expired IP attempt to be purged from GateHandler.attempts")
	}
	if !recentStillPresent {
		t.Fatal("expected recent IP attempt to remain in GateHandler.attempts")
	}
}
