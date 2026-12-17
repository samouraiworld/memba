package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/samouraiworld/memba/backend/gen/memba/v1/membav1connect"
	"github.com/samouraiworld/memba/backend/internal/ratelimit"
)

// GetWalletSessionToken has its own per-IP bucket on top of "rpc"; other RPCs
// of the same IP do not spend it.
func TestWalletSessionRateLimit(t *testing.T) {
	prev := limiter
	limiter = ratelimit.New(t.Context(), map[string]ratelimit.Config{
		"rpc":            {MaxRequests: 100, Window: time.Minute},
		"wallet_session": {MaxRequests: 2, Window: time.Minute},
	})
	t.Cleanup(func() { limiter = prev })

	reached := 0
	route := rateLimitMiddleware("rpc", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached++ }))
	call := func(path, ip string) int {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.RemoteAddr = ip + ":1234"
		route.ServeHTTP(rec, req)
		return rec.Code
	}
	exchange := membav1connect.MultisigServiceGetWalletSessionTokenProcedure
	for i := range 2 {
		if c := call(exchange, "203.0.113.7"); c != http.StatusOK {
			t.Fatalf("exchange %d: got %d", i+1, c)
		}
	}
	if c := call(exchange, "203.0.113.7"); c != http.StatusTooManyRequests {
		t.Fatalf("third exchange in a minute: got %d, want 429", c)
	}
	if c := call(membav1connect.MultisigServiceGetTokenProcedure, "203.0.113.7"); c != http.StatusOK {
		t.Fatalf("another RPC of the same IP: got %d", c)
	}
	if c := call(exchange, "198.51.100.9"); c != http.StatusOK {
		t.Fatalf("another subnet: got %d", c)
	}
	if reached != 4 {
		t.Fatalf("handler reached %d times, want 4", reached)
	}
	if ratelimit.DefaultConfigs()["wallet_session"].MaxRequests == 0 {
		t.Fatal("no default wallet_session bucket")
	}
}
