package service

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	membav1 "github.com/samouraiworld/memba/backend/gen/memba/v1"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/db"
	"google.golang.org/protobuf/encoding/protojson"
)

const loginTestChain = "test12"

// loginTestKey is the server key every service of these tests shares, as a
// restarted production server does through ED25519_SEED.
var loginTestKey = ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))

// openLoginDB opens (and migrates) a file database, so a test can close it and
// open it again like a restarted server.
func openLoginDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	database, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(database); err != nil {
		t.Fatal(err)
	}
	return database
}

func loginService(database *sql.DB) *MultisigService {
	return &MultisigService{db: database, privateKey: loginTestKey, publicKey: loginTestKey.Public().(ed25519.PublicKey)}
}

// signedLoginRequest asks svc for a challenge and returns the GetToken request
// of a fresh wallet that signs it (memo naming the default domain), plus the
// wallet key and address so a test can re-sign.
func signedLoginRequest(t *testing.T, svc *MultisigService) (*membav1.GetTokenRequest, *membav1.Challenge, *secp256k1.PrivKey, string) {
	t.Helper()
	priv := secp256k1.GenPrivKey()
	pub := priv.PubKey().(*secp256k1.PubKey)
	pubkeyJSON := fmt.Sprintf(`{"type":"tendermint/PubKeySecp256k1","value":"%s"}`, base64.StdEncoding.EncodeToString(pub.Key))
	addr, err := bech32.ConvertAndEncode("g", pub.Address().Bytes())
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.GetChallenge(context.Background(), connect.NewRequest(&membav1.GetChallengeRequest{UserPubkeyJson: pubkeyJSON, ChainId: loginTestChain}))
	if err != nil {
		t.Fatal(err)
	}
	ch := res.Msg.GetChallenge()
	info, err := protojson.Marshal(&membav1.TokenRequestInfo{
		Kind: auth.ClientMagic, UserBech32Prefix: "g", UserPubkeyJson: pubkeyJSON, ChainId: loginTestChain, Challenge: ch,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &membav1.GetTokenRequest{InfoJson: string(info), UserSignature: signLogin(t, priv, addr, ch.GetNonce())}, ch, priv, addr
}

func signLogin(t *testing.T, priv *secp256k1.PrivKey, addr string, nonce []byte) string {
	t.Helper()
	sb, err := auth.LoginChallengeSignBytes(auth.DefaultLoginDomain, loginTestChain, addr, nonce)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := priv.Sign(sb)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func getToken(svc *MultisigService, req *membav1.GetTokenRequest) (*membav1.Token, error) {
	res, err := svc.GetToken(context.Background(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return res.Msg.GetAuthToken(), nil
}

func wantReplayDenied(t *testing.T, err error, what string) {
	t.Helper()
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("%s: want permission denied, got %v", what, err)
	}
	if ce := new(connect.Error); err != nil && asConnect(err, &ce) && ce.Message() != "" {
		t.Fatalf("%s: denial must be message-less, got %q", what, ce.Message())
	}
}

func asConnect(err error, target **connect.Error) bool {
	ce, ok := err.(*connect.Error)
	if ok {
		*target = ce
	}
	return ok
}

// The same signed challenge gives a session once: a second submission is
// refused, also by a restarted server (new process, same database).
func TestGetToken_ReplayRefusedAcrossRestart(t *testing.T) {
	t.Setenv(auth.AllowUnsignedAuthEnv, "")
	path := filepath.Join(t.TempDir(), "memba.db")
	first := openLoginDB(t, path)
	svc := loginService(first)
	req, ch, _, _ := signedLoginRequest(t, svc)

	tok, err := getToken(svc, req)
	if err != nil {
		t.Fatalf("first login: %v", err)
	}
	if tok.GetChainId() != loginTestChain {
		t.Fatalf("token chain = %q, want %q", tok.GetChainId(), loginTestChain)
	}
	_, err = getToken(svc, req)
	wantReplayDenied(t, err, "replay on the same server")

	// The row lives until the challenge expires.
	var expiresAt int64
	if err := first.QueryRow(`SELECT expires_at FROM adena_used_nonces WHERE nonce = ?`,
		base64.StdEncoding.EncodeToString(ch.GetNonce())).Scan(&expiresAt); err != nil {
		t.Fatal(err)
	}
	exp, _ := time.Parse(time.RFC3339, ch.GetExpiration())
	if expiresAt != exp.Unix() {
		t.Fatalf("expires_at = %d, want the challenge expiry %d", expiresAt, exp.Unix())
	}

	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second := openLoginDB(t, path)
	t.Cleanup(func() { _ = second.Close() })
	_, err = getToken(loginService(second), req)
	wantReplayDenied(t, err, "replay after a restart")
}

// Concurrent submissions of one signed challenge yield exactly one session.
func TestGetToken_ConcurrentDoubleSubmitOneSession(t *testing.T) {
	t.Setenv(auth.AllowUnsignedAuthEnv, "")
	database := openLoginDB(t, filepath.Join(t.TempDir(), "memba.db"))
	t.Cleanup(func() { _ = database.Close() })
	svc := loginService(database)
	req, _, _, _ := signedLoginRequest(t, svc)

	const n = 8
	var wg sync.WaitGroup
	errs := make([]error, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = getToken(svc, req)
		}(i)
	}
	close(start)
	wg.Wait()

	sessions := 0
	for _, err := range errs {
		switch {
		case err == nil:
			sessions++
		case connect.CodeOf(err) != connect.CodePermissionDenied:
			t.Fatalf("a losing submission must be a replay denial, got %v", err)
		}
	}
	if sessions != 1 {
		t.Fatalf("%d sessions from one signed challenge, want exactly 1", sessions)
	}
}

// A refused signature does not use the nonce: the real signature on the same
// challenge still signs in.
func TestGetToken_InvalidSignatureKeepsNonce(t *testing.T) {
	t.Setenv(auth.AllowUnsignedAuthEnv, "")
	h := setup(t)
	svc := loginService(h.db)
	req, ch, priv, addr := signedLoginRequest(t, svc)

	other := append([]byte(nil), ch.GetNonce()...)
	other[0] ^= 0xff
	forged := &membav1.GetTokenRequest{InfoJson: req.GetInfoJson(), UserSignature: signLogin(t, priv, addr, other)}
	if _, err := getToken(svc, forged); connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("invalid signature: want permission_denied, got %v", err)
	}
	var rows int
	if err := h.db.QueryRow(`SELECT COUNT(*) FROM adena_used_nonces`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("a refused login must not record its nonce: rows=%d err=%v", rows, err)
	}
	if _, err := getToken(svc, req); err != nil {
		t.Fatalf("the real login after a refused one must succeed: %v", err)
	}
}

// A failure of the used-nonce store decides nothing about the login: it is an
// internal error, never a denial the frontend would show as a refused sign-in.
func TestGetToken_NonceStoreFailureIsInternal(t *testing.T) {
	t.Setenv(auth.AllowUnsignedAuthEnv, "")
	h := setup(t)
	svc := loginService(h.db)
	req, _, _, _ := signedLoginRequest(t, svc)
	if _, err := h.db.Exec(`DROP TABLE adena_used_nonces`); err != nil {
		t.Fatal(err)
	}
	_, err := getToken(svc, req)
	if connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("nonce store failure: want internal, got %v", err)
	}
}

func TestPruneLoginNonces(t *testing.T) {
	h := setup(t)
	now := time.Now().Unix()
	// "grace" expired 60s ago: kept one challenge lifetime past expiry.
	for nonce, exp := range map[string]int64{"old": now - 3600, "grace": now - 60, "live": now + 300} {
		if _, err := h.db.Exec(`INSERT INTO adena_used_nonces (nonce, expires_at) VALUES (?, ?)`, nonce, exp); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.svc.PruneLoginNonces(context.Background()); err != nil {
		t.Fatal(err)
	}
	var left []string
	rows, err := h.db.Query(`SELECT nonce FROM adena_used_nonces`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		left = append(left, n)
	}
	slices.Sort(left)
	if !slices.Equal(left, []string{"grace", "live"}) {
		t.Fatalf("after pruning: %v, want [grace live]", left)
	}
}
