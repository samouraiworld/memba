package auth

import (
	"encoding/base64"
	"errors"
	"sync"
	"testing"
	"time"
)

// memNonces is an in-memory ConsumeNonceFunc for tests: the same contract as
// the adena_used_nonces table (first use true, any later use false).
type memNonces struct {
	mu   sync.Mutex
	used map[string]time.Time
}

func newMemNonces() *memNonces { return &memNonces{used: map[string]time.Time{}} }

func (m *memNonces) consume(nonce []byte, expiresAt time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := base64.StdEncoding.EncodeToString(nonce)
	if _, ok := m.used[k]; ok {
		return false, nil
	}
	m.used[k] = expiresAt
	return true, nil
}

// testLogin is the LoginPolicy of most tests: the default domain, a fresh
// in-memory nonce store, and the given server chain and accepted set.
func testLogin(defaultChainID string, accepted ...string) LoginPolicy {
	return LoginPolicy{
		ConsumeNonce:     newMemNonces().consume,
		DefaultChainID:   defaultChainID,
		AcceptedChainIDs: accepted,
	}
}

// signedLogin returns a TokenRequestInfo and a valid signature over the login
// doc for domain.
func signedLogin(t *testing.T, serverPriv []byte, domain, chainID string) (infoJSON, sig string) {
	t.Helper()
	infoJSON, priv, addr, challenge := loginAuthInfo(t, serverPriv, chainID)
	sb, err := LoginChallengeSignBytes(domain, chainID, addr, challenge.Nonce)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := priv.Sign(sb)
	if err != nil {
		t.Fatal(err)
	}
	return infoJSON, base64.StdEncoding.EncodeToString(raw)
}

func TestMakeToken_ReplayRefused(t *testing.T) {
	t.Setenv(AllowUnsignedAuthEnv, "")
	serverPub, serverPriv := generateTestKeypair(t)
	infoJSON, sig := signedLogin(t, serverPriv, DefaultLoginDomain, "test12")
	policy := testLogin("test12")

	if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, sig, policy); err != nil {
		t.Fatalf("first use must mint: %v", err)
	}
	_, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, sig, policy)
	if !errors.Is(err, ErrChallengeUsed) {
		t.Fatalf("second use: want ErrChallengeUsed, got %v", err)
	}
}

func TestMakeToken_InvalidSignatureDoesNotBurnNonce(t *testing.T) {
	t.Setenv(AllowUnsignedAuthEnv, "")
	serverPub, serverPriv := generateTestKeypair(t)
	infoJSON, priv, addr, challenge := loginAuthInfo(t, serverPriv, "test12")
	policy := testLogin("test12")

	bad := signWrongNonce(t, priv, "test12", addr, challenge.Nonce)
	if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, bad, policy); err == nil {
		t.Fatal("invalid signature must be refused")
	}
	sb, _ := LoginChallengeSignBytes(DefaultLoginDomain, "test12", addr, challenge.Nonce)
	raw, _ := priv.Sign(sb)
	if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, base64.StdEncoding.EncodeToString(raw), policy); err != nil {
		t.Fatalf("the real login after a refused forgery must still mint: %v", err)
	}
}

func TestMakeToken_NonceExpiresWithChallenge(t *testing.T) {
	t.Setenv(AllowUnsignedAuthEnv, "")
	serverPub, serverPriv := generateTestKeypair(t)
	infoJSON, sig := signedLogin(t, serverPriv, DefaultLoginDomain, "test12")
	var gotNonce []byte
	var gotExp time.Time
	policy := testLogin("test12")
	policy.ConsumeNonce = func(n []byte, exp time.Time) (bool, error) {
		gotNonce, gotExp = n, exp
		return true, nil
	}
	if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, sig, policy); err != nil {
		t.Fatal(err)
	}
	if len(gotNonce) != 32 {
		t.Fatalf("consumed nonce has %d bytes, want 32", len(gotNonce))
	}
	// loginAuthInfo issues a one-hour challenge.
	if d := time.Until(gotExp); d < 59*time.Minute || d > time.Hour {
		t.Fatalf("expires_at must be the challenge expiry (~1h ahead), got %v", d)
	}
}

func TestMakeToken_NonceStoreErrorFailsClosed(t *testing.T) {
	t.Setenv(AllowUnsignedAuthEnv, "")
	serverPub, serverPriv := generateTestKeypair(t)
	infoJSON, sig := signedLogin(t, serverPriv, DefaultLoginDomain, "test12")
	storeErr := errors.New("disk full")
	policy := testLogin("test12")
	policy.ConsumeNonce = func([]byte, time.Time) (bool, error) { return false, storeErr }
	if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, sig, policy); !errors.Is(err, storeErr) {
		t.Fatalf("a nonce store failure must refuse the login, got %v", err)
	}
	policy.ConsumeNonce = nil
	if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, sig, policy); err == nil {
		t.Fatal("a policy without a nonce store must refuse to mint")
	}
}

func TestMakeToken_MemoDomain(t *testing.T) {
	t.Setenv(AllowUnsignedAuthEnv, "")
	serverPub, serverPriv := generateTestKeypair(t)

	t.Run("listed domain mints", func(t *testing.T) {
		infoJSON, sig := signedLogin(t, serverPriv, "localhost:5173", "test12")
		policy := testLogin("test12")
		policy.Domains = []string{"memba.club", "localhost:5173"}
		if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, sig, policy); err != nil {
			t.Fatalf("a memo naming a listed domain must mint: %v", err)
		}
	})
	t.Run("unlisted domain refused", func(t *testing.T) {
		infoJSON, sig := signedLogin(t, serverPriv, "evil.example", "test12")
		if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, sig, testLogin("test12")); err == nil {
			t.Fatal("a memo naming an unlisted domain must be refused")
		}
	})
}

func TestMakeToken_NoChainRefused(t *testing.T) {
	t.Setenv(AllowUnsignedAuthEnv, "1")
	serverPub, serverPriv := generateTestKeypair(t)
	infoJSON := buildEmptySigAuthInfo(t, serverPriv, "")
	if _, err := MakeToken(serverPriv, serverPub, time.Hour, infoJSON, "", testLogin("")); !errors.Is(err, ErrLoginNoChain) {
		t.Fatalf("a login with no chain from the client and no server default must be refused for that reason, got %v", err)
	}
}

func TestParseLoginDomains(t *testing.T) {
	for raw, want := range map[string][]string{
		"":                                      {DefaultLoginDomain},
		" , ":                                   {DefaultLoginDomain},
		"memba.club":                            {"memba.club"},
		"Memba.Club, localhost:5173,memba.club": {"memba.club", "localhost:5173"},
	} {
		got, err := ParseLoginDomains(raw)
		if err != nil || len(got) != len(want) {
			t.Fatalf("ParseLoginDomains(%q) = %v, %v; want %v", raw, got, err, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("ParseLoginDomains(%q) = %v; want %v", raw, got, want)
			}
		}
	}
	for _, bad := range []string{"https://memba.club", "memba.club/os", "memba club", "a|b", "-memba.club", "memba.club:"} {
		if _, err := ParseLoginDomains(bad); err == nil {
			t.Errorf("ParseLoginDomains(%q) must fail", bad)
		}
	}
}
